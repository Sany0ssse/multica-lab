# Run Multica locally from this checkout

Modified by Multica community fork contributors.

The local profile runs the web app, API and PostgreSQL on a single machine. It publishes only two ports on `127.0.0.1`. The app images build from this checkout. Docker can download base images and dependencies during build. The profile does not mount host directories, install a host CLI, start an agent daemon or sign in to a provider.

Use Docker Compose v2 with Linux containers, Node.js 22 and a local Docker context. Run these commands from the repository root in PowerShell or a POSIX shell. Choose a machine where the Compose project `multica-lab` is unused. Reusing the name would also reuse that project's volumes.

## 1. Prepare the local profile

```sh
node scripts/local-check.mjs init
node scripts/local-check.mjs check
```

For live co-editing in Docs, use `node scripts/local-check.mjs init --collab` in place of the first command. The additional service runs only with that profile. Its port and the API callback stay inside Compose.

`init` creates a private `.env.lab` once. It generates independent secrets for PostgreSQL, JWT signing, VCS credentials and two-factor authentication. The optional collab profile also gets a separate shared secret. Keep this file with your private backups. A second call refuses to overwrite it.

`check` renders the configuration using Docker Compose. It validates the local login policy, build sources, service addresses, named volumes and secrets without printing their values. It neither builds images nor starts services. A passing check cannot confirm that ports are free or the application runs. If shell overrides are reported, use a clean shell for **all** commands. Compose gives the invoking shell precedence over the environment file.

| Service | Address on this computer | Inside Compose |
| --- | --- | --- |
| Web | `http://127.0.0.1:3400` | `frontend:3000` |
| API | `http://127.0.0.1:8400` | `backend:8080` |
| WebSocket | `ws://127.0.0.1:8400/ws` | `backend:8080/ws` |
| PostgreSQL with pgvector | Private network | `postgres:5432` |
| Optional co-editing | Through the API | `collab:8095` |

If a port is busy, change `FRONTEND_PORT` together with `FRONTEND_ORIGIN` and `MULTICA_APP_URL`, or `BACKEND_PORT` together with `NEXT_PUBLIC_API_URL`, `MULTICA_DAEMON_SERVER_URL` and `NEXT_PUBLIC_WS_URL`. Keep the hostname `127.0.0.1` throughout and run the check again.

## 2. Build and start

```sh
docker compose --env-file .env.lab -p multica-lab -f docker-compose.selfhost.yml up -d --build
docker compose --env-file .env.lab -p multica-lab -f docker-compose.selfhost.yml ps
```

The API entrypoint runs the database migrations. Wait until [API readiness](http://127.0.0.1:8400/readyz) returns HTTP 200. If startup fails, check the backend and database logs on this machine.

## 3. Sign in

1. Use a separate browser profile if another installation runs on the same host. Cookies can be shared across ports. Open [Sign in](http://127.0.0.1:3400/login) and request a code for `owner@example.invalid`. The generated profile restricts signup and account access to this reserved address.
2. With SMTP and Resend unset, the API writes the login code to its local log. Read it privately.

   ```sh
   docker compose --env-file .env.lab -p multica-lab -f docker-compose.selfhost.yml logs --since 5m backend
   ```

3. Enter the newest code within ten minutes. Wait at least a minute before requesting another one. Create a workspace when prompted. The browser works without connecting a runtime.

Keep logs private. Anyone who can access the log can obtain the code. The local profile disables self-host deployment telemetry with `DO_NOT_TRACK=1` and Next.js telemetry with `NEXT_TELEMETRY_DISABLED=1`. Optional integrations can still use the network if configured separately.

## Stop, restart and update

```sh
docker compose --env-file .env.lab -p multica-lab -f docker-compose.selfhost.yml down
```

Omit `-v` to preserve `multica-lab_pgdata` and `multica-lab_backend_uploads`. Reuse the same environment file and build command to start again. PostgreSQL uses its initial password when creating the volume. Editing only the environment file later can lock the API out of the database.

Back up PostgreSQL, uploads and `.env.lab` before updating. Review migrations, update your local source, rebuild and verify readiness. The in-process scheduler maintains usage dashboard rollups. See [advanced configuration](SELF_HOSTING_ADVANCED.md#usage-dashboard-rollup) for existing deployments.

## Separate development and shared deployments

`make selfhost` and `make selfhost-build` use `.env` and the separate default Compose project `multica-lab-dev`. They do not operate the generated profile above. The general `.env.example` includes development placeholders and optional integrations.

For a shared deployment, use a separate project, set both `ALLOWED_EMAILS` and `ACCESS_ALLOWED_EMAILS` to the intended accounts and configure [SMTP or Resend](SELF_HOSTING_ADVANCED.md#email-required-for-authentication) **before the first login**. Keep `APP_ENV=production` and leave `MULTICA_DEV_VERIFICATION_CODE` empty. The local profile checker deliberately rejects custom accounts and mail settings. For those settings, use `docker compose -f docker-compose.selfhost.yml config --quiet` with the separate development environment. See the [advanced guide](SELF_HOSTING_ADVANCED.md) for private infrastructure, optional integrations and reverse proxies.
