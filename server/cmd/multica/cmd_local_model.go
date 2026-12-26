// Modified by Multica community fork contributors.

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/multica-ai/multica/server/internal/cli"
	"github.com/multica-ai/multica/server/internal/localmodel"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

func newLocalModelCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "model", Short: "Manage local models owned by Multica"}
	for _, action := range []string{"list", "install", "import", "start", "stop", "check", "configure"} {
		action := action
		usage, args := action, cobra.NoArgs
		if action == "import" {
			usage, args = "import <file.gguf>", exactArgs(1)
		}
		if action == "start" || action == "stop" || action == "check" || action == "configure" {
			usage, args = action+" <model-id>", exactArgs(1)
		}
		sub := &cobra.Command{Use: usage, Short: map[string]string{
			"list": "List local models and current state", "install": "Install the pinned inference engine",
			"import": "Import a GGUF without starting it", "start": "Start one model and its agent runtime",
			"stop": "Stop one model and disable automatic restart", "check": "Check tool compatibility on a running model",
			"configure": "Change a stopped model's settings",
		}[action], Args: args, RunE: func(cmd *cobra.Command, args []string) error { return runLocalModel(cmd, action, args) }}
		if action == "import" || action == "configure" {
			sub.Flags().String("name", "", "Model display name")
		}
		if action == "configure" {
			sub.Flags().Int("context", 8192, "Context tokens (1024–131072)")
			sub.Flags().Int("gpu-layers", 0, "GPU layers: 0 = CPU, -1 = automatic, positive = layer limit")
		}
		cmd.AddCommand(sub)
	}
	return cmd
}

func init() { runtimeCmd.AddCommand(newLocalModelCmd()) }

func runLocalModel(cmd *cobra.Command, action string, args []string) error {
	client, err := newAPIClient(cmd)
	if err != nil {
		return err
	}
	// Import/install may copy large files. Ordinary state commands stay short.
	timeout := 30 * time.Second
	if action == "import" || action == "install" {
		timeout = 15 * time.Minute
	}
	if action == "check" {
		timeout = 100 * time.Second
	}
	client.HTTPClient.Timeout = timeout
	ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
	defer cancel()
	var out any
	path := "/api/local-models"
	if action == "start" || action == "stop" || action == "check" || action == "configure" {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return errors.New("model ID must be a UUID; use runtime model list")
		}
		path += "/" + id.String()
	}
	switch action {
	case "list":
		err = client.GetJSON(ctx, path, &out)
	case "install":
		err = client.PostJSON(ctx, path+"/engine", nil, &out)
	case "start", "stop":
		err = client.PostJSON(ctx, path+"/"+action, nil, &out)
	case "check":
		err = client.PostJSON(ctx, path+"/check-tools", nil, &out)
	case "import":
		file, e := os.Open(args[0])
		if e != nil {
			return e
		}
		defer file.Close()
		info, e := file.Stat()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() < 24 || info.Size() > localmodel.MaxModelBytes {
			return errors.New("expected a regular GGUF file, 24 bytes to 64 GiB")
		}
		name, _ := cmd.Flags().GetString("name")
		if strings.TrimSpace(name) == "" {
			name = strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0]))
		}
		err = client.ImportLocalModel(ctx, name, file, &out)
	case "configure":
		var list struct {
			Models []localmodel.Model `json:"models"`
		}
		if err = client.GetJSON(ctx, "/api/local-models", &list); err != nil {
			return err
		}
		var selected *localmodel.Model
		for _, m := range list.Models {
			if path == "/api/local-models/"+m.ID {
				selected = &m
				break
			}
		}
		if selected == nil {
			return errors.New("local model not found in this workspace")
		}
		if cmd.Flags().Changed("name") {
			selected.Name, _ = cmd.Flags().GetString("name")
		}
		if cmd.Flags().Changed("context") {
			selected.ContextSize, _ = cmd.Flags().GetInt("context")
		}
		if cmd.Flags().Changed("gpu-layers") {
			selected.GPULayers, _ = cmd.Flags().GetInt("gpu-layers")
		}
		err = client.PutJSON(ctx, path, map[string]any{"name": selected.Name, "context_size": selected.ContextSize, "gpu_layers": selected.GPULayers}, &out)
	default:
		return fmt.Errorf("unknown local model action %q", action)
	}
	if err != nil {
		return err
	}
	return cli.PrintJSON(cmd.OutOrStdout(), out)
}
