// Modified by Multica community fork contributors.
// Only create a new local profile or validate a rendered Compose model.
import { spawnSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = new URL("../", import.meta.url);
const project = "multica-lab";
const compose = "docker-compose.selfhost.yml";
const profile = ".env.lab";
const account = "owner@example.invalid";

export function freshSettings(collab = false) {
  return {
    POSTGRES_USER: "multica",
    POSTGRES_DB: "multica_lab",
    POSTGRES_PASSWORD: randomBytes(32).toString("hex"),
    JWT_SECRET: randomBytes(32).toString("hex"),
    MULTICA_VCS_SECRET_KEY: randomBytes(32).toString("base64"),
    MULTICA_TWO_FACTOR_SECRET_KEY: randomBytes(32).toString("base64"),
    FRONTEND_PORT: "3400",
    BACKEND_PORT: "8400",
    MULTICA_RUNTIME_TARGET: "runtime",
    MULTICA_LOCAL_SHELL: "false",
    FRONTEND_ORIGIN: "http://127.0.0.1:3400",
    MULTICA_APP_URL: "http://127.0.0.1:3400",
    NEXT_PUBLIC_API_URL: "http://127.0.0.1:8400",
    MULTICA_DAEMON_SERVER_URL: "http://127.0.0.1:8400",
    NEXT_PUBLIC_WS_URL: "ws://127.0.0.1:8400/ws",
    APP_ENV: "production",
    ALLOW_SIGNUP: "true",
    ALLOWED_EMAILS: account,
    ACCESS_ALLOWED_EMAILS: account,
    DO_NOT_TRACK: "1",
    ...(collab ? {
      COMPOSE_PROFILES: "collab",
      COLLAB_SECRET: randomBytes(32).toString("hex"),
    } : {}),
  };
}

function init(collab) {
  const lines = Object.entries(freshSettings(collab)).map(([key, value]) => `${key}=${value}`);
  writeFileSync(new URL(profile, root), lines.join("\n") + "\n", { flag: "wx", mode: 0o600 });
  console.log(`Created ${profile}. Keep it private and retain it with your backups.`);
}

// Compose gives shell variables precedence over --env-file. Reject overrides
// before invoking it, including bare feature flag entries and remote contexts.
export function checkInputs(text, env) {
  const allowed = new Set(Object.keys(freshSettings(true)));
  const keys = new Set();
  for (const line of text.split(/\r?\n/)) {
    if (!line.trim() || line.trim().startsWith("#")) continue;
    const key = line.split("=", 1)[0];
    if (!allowed.has(key) || keys.has(key) || !/^[A-Z_0-9]+=[\w.@/:+=-]+$/.test(line)) {
      throw new Error("Expected a single, plain value for each local profile setting.");
    }
    keys.add(key);
  }
  const template = readFileSync(new URL(compose, root), "utf8");
  const inputs = new Set([...template.matchAll(/\$\{([A-Z][A-Z0-9_]*)/g)].map((match) => match[1]));
  const conflicts = Object.keys(env).filter((key) =>
    inputs.has(key.toUpperCase()) || /^(FF_|COMPOSE_|DOCKER_(HOST|CONTEXT)$)/i.test(key));
  if (conflicts.length) {
    throw new Error(`Open a clean shell without these Compose overrides: ${conflicts.join(", ")}`);
  }
}

export function checkModel(config) {
  const { backend, frontend, postgres, collab } = config.services;
  const api = backend.environment;
  const web = frontend.environment;
  const db = postgres.environment;
  if (!["true", "false"].includes(api.MULTICA_LOCAL_SHELL) ||
      (api.MULTICA_LOCAL_SHELL === "true" && backend.build?.target !== "local-models")) {
    throw new Error("Local shell access requires explicit opt-in and the local-models target.");
  }
  if (!["runtime", "local-models"].includes(backend.build?.target) ||
      config.volumes.backend_models?.name !== project + "_backend_models" ||
      !backend.volumes?.some((v) => v.source === "backend_models" && v.target === "/app/data/models")) {
    throw new Error("Expected the standard or local-models build and private model volume.");
  }
  const sources = [[backend, "Dockerfile", "backend"], [frontend, "Dockerfile.web", "web"]];
  if (collab) sources.push([collab, "Dockerfile.collab", "collab"]);
  if (config.name !== project || Object.keys(config.services).length !== sources.length + 1 ||
      postgres.ports?.length || collab?.ports?.length ||
      sources.some(([service, file, name]) =>
        service.build?.dockerfile !== file || service.pull_policy !== "build" ||
        service.image !== `${project}-${name}:local`) ||
      [frontend, backend].some((service) => service.ports?.length !== 1 ||
        service.ports[0].host_ip !== "127.0.0.1" ||
        !/^[1-9]\d{0,4}$/.test(service.ports[0].published) || +service.ports[0].published > 65535) ||
      Object.values(config.services).some((service) =>
        service.network_mode || service.privileged ||
        service.volumes?.some((v) => v.type !== "volume")) ||
      ["pgdata", "backend_uploads"].some((key) => config.volumes[key]?.name !== project + "_" + key)) {
    throw new Error("Expected source builds, private database, named volumes and loopback ports.");
  }
  const origin = `http://127.0.0.1:${frontend.ports[0].published}`;
  const apiOrigin = `http://127.0.0.1:${backend.ports[0].published}`;
  if (origin === apiOrigin || api.FRONTEND_ORIGIN !== origin || api.MULTICA_APP_URL !== origin ||
      api.MULTICA_DAEMON_SERVER_URL !== apiOrigin || web.NEXT_PUBLIC_API_URL !== apiOrigin ||
      web.NEXT_PUBLIC_WS_URL !== apiOrigin.replace("http:", "ws:") + "/ws" ||
      web.REMOTE_API_URL !== "http://backend:8080") {
    throw new Error("Check both host ports and their matching browser URLs in .env.lab.");
  }
  const secrets = [db.POSTGRES_PASSWORD, api.JWT_SECRET, ...(collab ? [api.COLLAB_SECRET] : [])];
  const keys = [api.MULTICA_VCS_SECRET_KEY, api.MULTICA_TWO_FACTOR_SECRET_KEY];
  if (db.POSTGRES_DB !== "multica_lab" || db.POSTGRES_USER !== "multica" ||
      api.DATABASE_URL !== `postgres://multica:${db.POSTGRES_PASSWORD}@postgres:5432/multica_lab?sslmode=disable` ||
      secrets.some((value) => !/^[0-9a-f]{64}$/.test(value)) ||
      keys.some((value) => !/^[A-Za-z0-9+/]{43}=$/.test(value)) ||
      new Set([...secrets, ...keys.map((v) => Buffer.from(v, "base64").toString("hex"))]).size !== secrets.length + keys.length) {
    throw new Error("Expected independent generated database, signing and encryption secrets.");
  }
  if (collab ? (api.COLLAB_SECRET !== collab.environment.COLLAB_SECRET ||
      api.COLLAB_INTERNAL_URL !== "http://collab:8095" || collab.environment.MULTICA_API_URL !== "http://backend:8096")
    : (api.COLLAB_SECRET || api.COLLAB_INTERNAL_URL)) {
    throw new Error("Configure the collab profile and its shared secret together.");
  }
  if (api.APP_ENV !== "production" || api.ALLOW_SIGNUP !== "true" || api.ALLOWED_EMAILS !== account ||
      api.ACCESS_ALLOWED_EMAILS !== account ||
      api.ALLOWED_EMAIL_DOMAINS || api.MULTICA_DEV_VERIFICATION_CODE || api.RESEND_API_KEY || api.SMTP_HOST ||
      api.MULTICA_CLOUD_URL || api.DO_NOT_TRACK !== "1" || web.NEXT_TELEMETRY_DISABLED !== "1") {
    throw new Error("Expected the private local login profile. See SELF_HOSTING.md for custom settings.");
  }
  return { origin, apiOrigin };
}

function check() {
  checkInputs(readFileSync(new URL(profile, root), "utf8"), process.env);
  const result = spawnSync("docker", [
    "compose", "--env-file", profile, "-p", project, "-f", compose, "config", "--format", "json",
  ], { cwd: fileURLToPath(root), encoding: "utf8", windowsHide: true });
  // Diagnostics and raw configuration may contain secrets.
  if (result.status !== 0) throw new Error("Check Docker Compose and .env.lab with config --quiet.");
  const { origin, apiOrigin } = checkModel(JSON.parse(result.stdout));
  console.log(`Configuration checked for ${origin} and ${apiOrigin}. No services started.`);
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  try {
    const [mode = "check", flag] = process.argv.slice(2);
    if (mode === "init" && (!flag || flag === "--collab")) init(flag === "--collab");
    else if (mode === "check" && !flag) check();
    else throw new Error("Usage: node scripts/local-check.mjs [init [--collab]|check]");
  } catch (error) {
    if (error.code === "EEXIST") console.error(`${profile} already exists. Nothing overwritten.`);
    else if (error.constructor === Error) console.error(error.message);
    else console.error("Could not verify the local profile. Check the files and Docker Compose version.");
    process.exitCode = 1;
  }
}
