# Build the Multica CLI from this checkout

<!-- Modified by Multica community fork contributors. -->

The local web stack works without a CLI. See [Self-hosting](SELF_HOSTING.md) to start the stack on loopback. Install a CLI only on a computer you plan to use as a runtime.

## Build from source

Use Go 1.26.9 or later and run the commands below from the root of this checkout. Go may need to download the modules pinned in `server/go.mod` and `server/go.sum`. The scripts build `./cmd/multica` from the local `server` directory with `-mod=readonly -trimpath -buildvcs=false`. They do not log in, change your default profile or start a daemon.

### Windows PowerShell

```powershell
.\scripts\install.ps1
& "$env:USERPROFILE\.multica-lab\bin\multica.exe" --profile lab version
```

The installer prepends its output directory to this PowerShell session's PATH.

### macOS and Linux

```bash
bash scripts/install.sh
export PATH="$HOME/.multica-lab/bin:$PATH"
"$HOME/.multica-lab/bin/multica" --profile lab version
```

The default location is `~/.multica-lab/bin`. An explicit `MULTICA_BIN_DIR` overrides it. Use a separate directory to protect any other CLI already on your machine. Check which executable you are using in each new terminal, or use its full path.

## Optional connection

Only run setup when you intend to sign in and start a daemon on this computer. The daemon may discover and use local coding tools. These addresses match the default `.env.lab` ports. For a different deployment, use its own addresses.

```text
multica --profile lab setup self-host --server-url http://127.0.0.1:8400 --app-url http://127.0.0.1:3400
multica --profile lab daemon status
```

The named profile stores configuration under `~/.multica/profiles/lab`. Keep using `--profile lab` for subsequent commands. Choose a different unused profile if you already use that name. To stop the daemon you explicitly started, run `multica --profile lab daemon stop`.

## Updates and Desktop

Rebuild from the desired checkout with the same installer. Desktop also builds its bundled CLI from source. Desktop checks local copies at startup and keeps its settings and named daemon profile separate. A packaged Desktop defaults to the local ports above, with optional settings in `~/.multica-lab/desktop.json`. Its daemon starts automatically only after you enable that preference.

No binary release feed is enabled by default. Maintainers who publish compatible builds can opt in by setting `MULTICA_RELEASE_REPOSITORY` to their trusted fork's GitHub `owner/repo` for the CLI and Desktop. For a matching web release page and runtime update hints, set `NEXT_PUBLIC_MULTICA_RELEASE_REPOSITORY` at web build time. Enable this only if the channel publishes the expected archives, checksums and Desktop metadata. The parent project's release repository is excluded.
