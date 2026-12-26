// Modified by Multica community fork contributors.

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/multica-ai/multica/server/internal/daemon/processtree"
	"github.com/multica-ai/multica/server/internal/localmodel"
)

type localBackend struct{ cfg Config }

func (b *localBackend) Execute(parent context.Context, prompt string, opts ExecOptions) (*Session, error) {
	if b.cfg.LocalModel == nil || !filepath.IsAbs(opts.Cwd) {
		return nil, errors.New("local runtime is not configured")
	}
	ctx, cancel := runContext(parent, opts.Timeout)
	messages := make(chan Message, 64)
	results := make(chan Result, 1)
	var terminal atomic.Bool
	go func() {
		defer cancel()
		defer close(results)
		start := time.Now()
		result := Result{Status: "failed", Usage: map[string]TokenUsage{}}
		defer func() {
			result.DurationMs = time.Since(start).Milliseconds()
			terminal.Store(true)
			close(messages)
			results <- result
		}()
		scope := b.cfg.Env["MULTICA_AGENT_ID"]
		if scope == "" {
			result.Error = "local task is missing its agent identity"
			return
		}
		binding := b.cfg.LocalModel
		history := []localmodel.ChatMessage{}
		if opts.ResumeSessionID != "" {
			var err error
			history, err = binding.LoadSession(scope, opts.ResumeSessionID, opts.Model)
			if err != nil {
				result.ResumeRejected = true
				result.Error = "local conversation is unavailable"
				return
			}
		}
		brief := opts.SystemPrompt
		if !b.cfg.LocalStudyTurn {
			brief += "\nUse available tools for actions and observations. Never invent a tool result. Report failures explicitly. Files are relative to the current task directory."
			if localShellEnabled() {
				brief += " The platform CLI is available through run_command."
			}
		}
		if len(history) == 0 {
			history = append(history, localmodel.ChatMessage{Role: "system", Content: brief})
		} else {
			history[0] = localmodel.ChatMessage{Role: "system", Content: brief}
		}
		history = append(history, localmodel.ChatMessage{Role: "user", Content: prompt})
		var tools []localmodel.Tool
		cleanup := func() {}
		var err error
		if !b.cfg.LocalStudyTurn {
			tools, cleanup, err = localWorkTools(opts.Cwd, b.cfg.Env)
			if err != nil {
				result.Error = err.Error()
				return
			}
			tools = append(tools, localPlatformTools(b.cfg.Env)...)
		}
		defer cleanup()
		turns := opts.MaxTurns
		if turns <= 0 {
			turns = 32
		}
		out, err := localmodel.RunConversation(ctx, binding.Complete, localmodel.ChatRequest{Model: opts.Model, Messages: history, MaxTokens: 4096, Temperature: 0.2, Template: map[string]any{"enable_thinking": false}}, tools, turns, func(e localmodel.Event) {
			msg := Message{Type: MessageType(e.Type), Content: e.Text, Tool: e.Tool, CallID: e.CallID, Output: e.Text, Status: e.Text}
			if len(e.Input) > 0 {
				_ = json.Unmarshal(e.Input, &msg.Input)
			}
			select {
			case messages <- msg:
			case <-ctx.Done():
			}
		})
		result.Output = out.Text
		result.Usage[opts.Model] = TokenUsage{InputTokens: out.Usage.InputTokens, OutputTokens: out.Usage.OutputTokens}
		// Only complete message/tool pairs are resumable. Cancellation or a tool
		// failure may leave an unfinished call at the tail; retain the old session.
		if err != nil {
			result.Error = err.Error()
			if ctx.Err() != nil {
				result.Status = "cancelled"
			}
			return
		}
		result.SessionID, err = binding.SaveSession(scope, opts.ResumeSessionID, opts.Model, out.Messages)
		if err != nil {
			result.Error = err.Error()
			return
		}
		result.Status = "completed"
	}()
	return &Session{Messages: messages, Result: results, TerminalObserved: terminal.Load}, nil
}

func localShellEnabled() bool {
	// Only the server operator can authorize running commands. Never inspect
	// custom environment values provided by an agent or workspace.
	return os.Getenv("MULTICA_LOCAL_SHELL") == "true"
}

func localWorkTools(cwd string, env map[string]string) ([]localmodel.Tool, func(), error) {
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return nil, nil, err
	}
	decode := func(raw json.RawMessage, out any) error {
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.DisallowUnknownFields()
		return d.Decode(out)
	}
	pathSchema := json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"],"additionalProperties":false}`)
	tools := []localmodel.Tool{
		{Name: "read_file", Description: "Read a UTF-8 file relative to the task directory. Maximum 96 KiB.", Schema: pathSchema, Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				Path string `json:"path"`
			}
			if err := decode(raw, &in); err != nil {
				return "", err
			}
			f, err := root.Open(in.Path)
			if err != nil {
				return "", err
			}
			defer f.Close()
			data, err := io.ReadAll(io.LimitReader(f, 96*1024))
			return string(data), err
		}},
		{Name: "list_files", Description: "List one directory relative to the task directory. Use . for the root.", Schema: pathSchema, Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				Path string `json:"path"`
			}
			if err := decode(raw, &in); err != nil {
				return "", err
			}
			f, err := root.Open(in.Path)
			if err != nil {
				return "", err
			}
			defer f.Close()
			items, err := f.ReadDir(500)
			if err != nil && err != io.EOF {
				return "", err
			}
			names := []string{}
			for _, item := range items {
				name := item.Name()
				if item.IsDir() {
					name += "/"
				}
				names = append(names, name)
			}
			return strings.Join(names, "\n"), nil
		}},
		{Name: "write_file", Description: "Write a UTF-8 file inside the task directory.", Schema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"],"additionalProperties":false}`), Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := decode(raw, &in); err != nil {
				return "", err
			}
			if len(in.Content) > 128*1024 {
				return "", errors.New("file content is too large")
			}
			if err := root.MkdirAll(filepath.Dir(in.Path), 0700); err != nil {
				return "", err
			}
			if err := root.WriteFile(in.Path, []byte(in.Content), 0600); err != nil {
				return "", err
			}
			return "File written", nil
		}},
		{Name: "run_command", Description: "Run a command in the task directory. On Windows use PowerShell; on other systems use sh. Use multica for platform actions. Commands have a 120-second limit.", Schema: json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"}},"required":["command"],"additionalProperties":false}`), Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				Command string `json:"command"`
			}
			if err := decode(raw, &in); err != nil {
				return "", err
			}
			if in.Command == "" || len(in.Command) > 32*1024 {
				return "", errors.New("invalid command")
			}
			ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
			defer cancel()
			var cmd *exec.Cmd
			if runtime.GOOS == "windows" {
				cmd = exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", in.Command)
			} else {
				cmd = exec.Command("sh", "-c", in.Command)
			}
			cmd.Dir = cwd
			cmd.Env = localProcessEnvironment()
			for k, v := range env {
				prefix := k + "="
				next := cmd.Env[:0]
				for _, item := range cmd.Env {
					if !strings.EqualFold(strings.SplitN(item, "=", 2)[0], k) {
						next = append(next, item)
					}
				}
				cmd.Env = append(next, prefix+v)
			}
			out := &localToolOutput{}
			cmd.Stdout, cmd.Stderr = out, out
			err := processtree.Run(ctx, cmd, 3*time.Second)
			if err != nil {
				return out.String() + "\n" + fmt.Sprint(err), nil
			}
			return out.String(), nil
		}},
	}
	if !localShellEnabled() {
		tools = slices.DeleteFunc(tools, func(tool localmodel.Tool) bool { return tool.Name == "run_command" })
	}
	return tools, func() { _ = root.Close() }, nil
}

// The application server holds database and signing credentials. A local agent
// receives only OS essentials plus its explicitly scoped task environment.
func localProcessEnvironment() []string {
	out := []string{}
	for _, key := range []string{"SystemRoot", "WINDIR", "COMSPEC", "PATH", "PATHEXT", "TEMP", "TMP", "TMPDIR", "LANG", "LC_ALL", "ProgramFiles", "ProgramFiles(x86)"} {
		if value, ok := os.LookupEnv(key); ok {
			out = append(out, key+"="+value)
		}
	}
	return out
}

type localToolOutput struct {
	mu        sync.Mutex
	data      []byte
	truncated bool
}

func (w *localToolOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	remaining := 48*1024 - len(w.data)
	if len(p) > remaining {
		p = p[:remaining]
		w.truncated = true
	}
	w.data = append(w.data, p...)
	return n, nil
}
func (w *localToolOutput) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := string(w.data)
	if w.truncated {
		out += "\n[Output truncated]"
	}
	return out
}
