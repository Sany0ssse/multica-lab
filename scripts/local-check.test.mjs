import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import test from "node:test";
import { checkInputs, checkModel, freshSettings } from "./local-check.mjs";

const root = new URL("../", import.meta.url);
const compose = "docker-compose.selfhost.yml";
const env = Object.fromEntries(Object.entries(process.env)
  .filter(([name]) => /^(path|systemroot|home|userprofile|temp|tmp|programfiles|programdata|appdata|localappdata)$/i.test(name)));
const hasCompose = spawnSync("docker", ["compose", "version"], { env, windowsHide: true }).status === 0;

function render(settings, dev = false) {
  const files = dev ? ["-f", "docker-compose.selfhost.build.yml"] : [];
  const result = spawnSync("docker", [
    "compose", "-p", "multica-lab", "-f", compose, ...files, "config", "--format", "json",
  ], {
    cwd: root,
    env: { ...env, COMPOSE_DISABLE_ENV_FILE: "1", ...settings },
    encoding: "utf8",
    windowsHide: true,
  });
  assert.equal(result.status, 0, "Compose failed to render the synthetic profile");
  return JSON.parse(result.stdout);
}

test("local settings are independent and reject inherited credentials", () => {
  const values = freshSettings(true);
  const text = Object.entries(values).map(([k, v]) => `${k}=${v}`).join("\n");
  assert.notEqual(values.JWT_SECRET, freshSettings().JWT_SECRET);
  checkInputs(text, {});
  for (const key of ["JWT_SECRET", "GITHUB_APP_ID", "SMTP_HOST", "DOCKER_HOST", "COMPOSE_PROFILES", "FF_LOCAL_SEARCH_INDEX"]) {
    assert.throws(() => checkInputs(text, { [key]: "private" }), /Compose overrides/);
  }
  for (const extra of ["ALLOWED_EMAILS=other", "AWS_ACCESS_KEY_ID=test", "COMPOSE_FILE=elsewhere"]) {
    assert.throws(() => checkInputs(text + "\n" + extra, {}), /plain value/);
  }
});

test("the self-host entry points build the checkout", () => {
  const source = (file) => readFileSync(new URL(file, root), "utf8");
  for (const file of [compose, "docker-compose.selfhost.build.yml", "scripts/selfhost-wait.sh"]) {
    assert.doesNotMatch(source(file), /ghcr\.io|brew install/);
  }
  const recipes = source("Makefile").split("\nselfhost:")[1].split("\nselfhost-stop:")[0];
  assert.doesNotMatch(recipes, /\bpull\b/);
  assert.equal(recipes.match(/up -d --build/g)?.length, 2);
});

for (const collab of [false, true]) {
  test(`Compose renders a private stack with collab=${collab}`, { skip: !hasCompose }, () => {
    const model = render(freshSettings(collab));
    assert.equal(Boolean(model.services.collab), collab);
    assert.deepEqual(checkModel(model), {
      origin: "http://127.0.0.1:3400",
      apiOrigin: "http://127.0.0.1:8400",
    });
    const backend = model.services.backend;
    backend.ports[0].host_ip = "0.0.0.0";
    assert.throws(() => checkModel(model), /loopback/);
    backend.ports[0].host_ip = "127.0.0.1";
    backend.environment.DO_NOT_TRACK = "0";
    assert.throws(() => checkModel(model), /local login/);
    backend.environment.DO_NOT_TRACK = "1";
    backend.environment.JWT_SECRET = model.services.postgres.environment.POSTGRES_PASSWORD;
    assert.throws(() => checkModel(model), /independent/);
  });
}

test("development override also uses local sources", { skip: !hasCompose }, () => {
  const { services } = render(freshSettings(true), true);
  for (const name of ["backend", "frontend", "collab"]) {
    assert.match(services[name].image, /^multica-lab-[a-z]+:dev$/);
    assert.ok(services[name].build);
    assert.equal(services[name].pull_policy, "build");
  }
});

test("the model manager requires the dedicated opt-in build target", { skip: !hasCompose }, () => {
  const settings = freshSettings();
  assert.equal(settings.MULTICA_LOCAL_SHELL, "false");
  assert.throws(() => checkModel(render({ ...settings, MULTICA_LOCAL_SHELL: "true" })), /shell access/);
  assert.equal(render(settings).services.backend.build.target, "runtime");
  const config = render({ ...settings, MULTICA_RUNTIME_TARGET: "local-models" });
  checkModel(config);
  assert.equal(config.services.backend.build.target, "local-models");
  assert.equal(config.services.backend.environment.MULTICA_LOCAL_SHELL, "false");
  config.services.backend.build.target = "builder";
  assert.throws(() => checkModel(config), /local-models build/);
});
