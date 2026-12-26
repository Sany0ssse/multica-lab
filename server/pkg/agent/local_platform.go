// Modified by Multica community fork contributors.

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/multica-ai/multica/server/internal/localmodel"
)

// Tools reuse the normal API and its task-scoped authorization, including
// manual Team ownership fences. Models never choose an endpoint or credential.
func localPlatformTools(env map[string]string) []localmodel.Tool {
	base, token, workspace := env["MULTICA_SERVER_URL"], env["MULTICA_TOKEN"], env["MULTICA_WORKSPACE_ID"]
	if base == "" || token == "" || workspace == "" {
		return nil
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
		var input io.Reader
		if body != nil {
			data, err := json.Marshal(body)
			if err != nil {
				return nil, err
			}
			input = bytes.NewReader(data)
		}
		req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, input)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Workspace-ID", workspace)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024+1))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("platform returned %d: %.1000s", resp.StatusCode, data)
		}
		if len(data) > 128*1024 || !json.Valid(data) {
			return nil, errors.New("platform response exceeds tool limits")
		}
		return data, nil
	}
	parse := func(raw json.RawMessage) (map[string]string, error) {
		var in map[string]string
		if json.Unmarshal(raw, &in) != nil {
			return nil, errors.New("invalid arguments")
		}
		id, err := uuid.Parse(in["issue_id"])
		if err != nil {
			return nil, errors.New("issue_id must be a UUID")
		}
		in["issue_id"] = id.String()
		return in, nil
	}
	return []localmodel.Tool{
		{Name: "get_issue", Description: "Read a Multica task and its recent root comments. An empty comments list means there is no comment history: proceed with the task description.", Schema: json.RawMessage(`{"type":"object","properties":{"issue_id":{"type":"string"}},"required":["issue_id"],"additionalProperties":false}`), Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			in, err := parse(raw)
			if err != nil {
				return "", err
			}
			path := "/api/issues/" + in["issue_id"]
			issue, err := request(ctx, "GET", path, nil)
			if err != nil {
				return "", err
			}
			comments, err := request(ctx, "GET", path+"/comments?roots_only=true&limit=30", nil)
			if err != nil {
				return "", err
			}
			data, err := json.Marshal(map[string]json.RawMessage{"issue": issue, "comments": comments})
			return string(data), err
		}},
		{Name: "comment_issue", Description: "Post a factual progress or result comment on a Multica task.", Schema: json.RawMessage(`{"type":"object","properties":{"issue_id":{"type":"string"},"content":{"type":"string"}},"required":["issue_id","content"],"additionalProperties":false}`), Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			in, err := parse(raw)
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(in["content"]) == "" || len(in["content"]) > 32000 {
				return "", errors.New("invalid comment content")
			}
			out, err := request(ctx, "POST", "/api/issues/"+in["issue_id"]+"/comments", map[string]string{"content": in["content"]})
			return string(out), err
		}},
		{Name: "update_issue_status", Description: "Change a task's status using its actual status ID, such as in_progress, in_review or done. Read the current task first and report API rejections.", Schema: json.RawMessage(`{"type":"object","properties":{"issue_id":{"type":"string"},"status":{"type":"string"}},"required":["issue_id","status"],"additionalProperties":false}`), Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			in, err := parse(raw)
			if err != nil {
				return "", err
			}
			if in["status"] == "" || len(in["status"]) > 128 {
				return "", errors.New("invalid status")
			}
			out, err := request(ctx, "PUT", "/api/issues/"+in["issue_id"], map[string]string{"status": in["status"]})
			return string(out), err
		}},
	}
}
