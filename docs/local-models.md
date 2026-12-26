# Local models in Multica

The **Runtimes → Local models** panel manages GGUF files on the Multica **server**. A model becomes an ordinary agent runtime. Several agents may share one model, each with its own instructions, skills and sessions. The worker claims one task at a time.

The feature is off by default. Opening Runtimes, enabling the manager and importing a file do not download weights or start inference. Starting a model enables restoration after server restart. Stopping it disables restoration.

## Enable a private server

Use the isolated [self-hosted setup](../SELF_HOSTING.md). Use a trusted workspace on one machine. Every signed-in human member of a workspace on an enabled server can import their own files. Do not enable this on a public service. The engine parses untrusted binary formats and shares a host with the API. Only accept models from a source you trust.

For a **fresh** Compose installation set this value in `.env.lab`, keeping the remaining generated settings intact.

```dotenv
MULTICA_RUNTIME_TARGET=local-models
MULTICA_LOCAL_SHELL=false
```

Run `node scripts/local-check.mjs check`, then use the normal self-host build command to rebuild the backend. The optional target runs as UID 10001, uses Ubuntu and glibc for the pinned Linux engine, and sets `MULTICA_LOCAL_MODELS_ROOT=/app/data/models` and `MULTICA_LOCAL_CLI_PATH=/app/multica`. No GPU devices are attached by default. The ordinary `runtime` target remains Alpine. For an existing installation, back up the volumes and verify that UID 10001 can write the uploads and models directories before switching. Never wipe a volume to change its permissions.

For a **native** server, set `MULTICA_LOCAL_MODELS_ROOT` to an absolute, private, writable directory outside user repositories and `MULTICA_LOCAL_CLI_PATH` to the absolute path of the [CLI built from the same checkout](../CLI_INSTALL.md). Run the service under a dedicated OS account. The worker connects to this API on its loopback port. Use a single backend instance per model directory and keep it reachable on IPv4 loopback.

## Import and run

1. Open **Runtimes** in the intended workspace. **Install engine** downloads the pinned llama.cpp b11063 archive from the upstream llama.cpp release and checks the embedded SHA-256 digest before extraction. The manifest covers Windows x64 and ARM64, Linux x64 and macOS ARM64. Other hosts cannot use this installer.
2. Select **Add model**. Choose a GGUF v2 or v3 file, a name and a context length of 1,024 to 131,072 tokens. Start with CPU and 8,192 tokens. The browser uploads in sequential chunks of up to 4 MiB. Allow space for both the temporary upload and verified copy, up to twice the file size. The maximum file size is 64 GiB. Header and checksum checks do not prove compatibility or safety.
3. **Import model** creates a private offline runtime. **Start** verifies the saved file again and starts a loopback-only process with its own key. During verification or loading, large models may take several minutes. Inspect **View error** on failure. Reduce context size or turn GPU off after stopping the model if memory is insufficient.
4. **Check tools** asks the running model to call one verification tool and repeat a fresh value from its result. A pass establishes this limited capability only. The test makes no changes to project files or issues.
5. In **Agents**, create an agent, select this runtime and give it clear instructions. Use the model selected by the runtime. Its immutable ID is `local:<sha256>`. Assign the agent a small test issue, then check the issue, tool transcript and usage. A different weight file requires a new import.
6. **Stop** interrupts work and releases the engine. Change settings while stopped. For server shutdown, enabled models retain their restart preference. To disable the manager completely, stop the models first, then return to the ordinary Compose target or remove the native root setting and restart. Keep the private data volume for future use.

## Tools and permissions

Only the owning member can see and control a model through this API. Task and MCP credentials cannot administer models. The managed worker uses an owner-bound, workspace-specific daemon token and ordinary task-scoped credentials. Removing workspace membership or revoking the worker credential stops renewal. Existing work can take up to the next periodic check to stop.

Ordinary agents can list, read and write files under their own task directory. They can read an issue and recent root comments, post a comment and request a status change through the usual Multica API. Server permissions and workflow checks still apply. The worker refuses attached user working directories. Resumed text is isolated by workspace, owner, model and agent. Each turn uses a private task directory. Isolated research turns have no local tools.

**Shell access is a separate operator decision.** Only set `MULTICA_LOCAL_SHELL=true` on a disposable, isolated host for trusted tasks. This adds `run_command` with a 120-second limit. A shell can access anything available to the OS account, including files and network services outside the task directory. It is not a sandbox. Keep it off for shared or sensitive machines. Do not mount personal homes, provider credentials or the Docker socket.

## CLI equivalents

Use the authenticated human profile and correct workspace. These commands illustrate the steps separately. Install and start only when intended.

```text
multica --profile lab runtime model list
multica --profile lab runtime model install
multica --profile lab runtime model import ./model.gguf --name Researcher
multica --profile lab runtime model configure <model-id> --context 8192 --gpu-layers 0
multica --profile lab runtime model start <model-id>
multica --profile lab runtime model check <model-id>
multica --profile lab runtime model stop <model-id>
```

The CLI streams the file directly. Its import may require a reverse proxy body limit and timeout large enough for a full model. GPU layers can be zero for CPU, −1 for automatic offload, or a positive layer count if the engine and host support it. Model weights, sessions and managed task files remain on the configured server. Back up this directory and the application database together.

### Browser import test

For a disposable E2E installation only, set `MULTICA_TEST_DISPOSABLE_MODEL_REGISTRY=1` for the Playwright test process and point the server at a new temporary model registry. Run `pnpm exec playwright test e2e/local-models.spec.ts` with the normal E2E harness. This uploads a synthetic GGUF header, edits its settings and checks persistence after reloading. The test leaves an offline runtime in the disposable installation. It never installs an engine or runs inference.
