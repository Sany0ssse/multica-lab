# Managed local models

<!-- Modified by Multica community fork contributors. -->

Local models are imported GGUF weights owned by one workspace member. The
Runtimes page installs the pinned inference engine and imports model files.
The model name is editable independently of an agent name. Model identity is
`local:<sha256>`. New weights require a new import.

Multica owns the inference process and local worker. Starting a model makes
its runtime available; stopping it cancels/drains work and releases resources.
Enabled models are restored with Multica. Import alone does not start work.
Only the model's owner can import, configure, start or stop it. The engine binds
to authenticated loopback.

Create agents through the ordinary Agents screen or CLI. Select the model's
runtime and set name, instructions, visibility and skill bindings explicitly.
Local agents use the ordinary task queue, scoped task credentials, transcripts,
issue workflow and monitoring. Assign an ordinary board issue directly to the agent.
One model processes one task at a time, even if several agents share it.

## Operator commands

Use the ordinary authenticated CLI profile and workspace. These commands return
JSON and never choose a different model automatically:

```sh
multica runtime model list
multica runtime model install
multica runtime model import "C:/Models/model.gguf" --name "Researcher"
multica runtime model configure <model-id> --context 8192 --gpu-layers 0
multica runtime model start <model-id>
multica runtime model check <model-id>
multica runtime model stop <model-id>
```

Import returns the model ID and its runtime ID, keeps the model stopped, and
streams the file without loading its weights into memory. Use the runtime ID
when creating an agent. Configure changes only the supplied settings. Stop
disables automatic restart. Starting it again enables it. GPU layers
default to zero (CPU). `-1` enables automatic GPU offload and a positive number
limits offloaded layers. CPU inference uses at most four threads, one model slot,
and half the logical processors. Actual RAM/VRAM needs still depend on the model
and context. No model is downloaded by engine installation.

## Host opt-in and capability

Set `MULTICA_LOCAL_MODELS_ROOT` to a private directory on the Multica
server host and `MULTICA_LOCAL_CLI_PATH` to the absolute path of its matching
Multica CLI. Restart the server. For Compose use `MULTICA_RUNTIME_TARGET=local-models`.
Listing or configuring models never downloads weights or starts inference.
Only explicitly enabled models restore automatically. Stop disables restoration.
The tool check demonstrates a single tool call. Use the private task directory.
The shell is unavailable unless the server operator enabled `MULTICA_LOCAL_SHELL=true`.
Use get_issue, comment_issue and update_issue_status for ordinary board work.
Validate actual task transcripts and results before relying on a model.
