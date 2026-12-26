import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdir, mkdtemp, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium } from "@playwright/test";
import { inspect, imageReport } from "./check-interface.mjs";

const plan = {
  head: "a".repeat(40),
  steps: [
    { type: "fill", selector: "input", value: "Sample" },
    { type: "click", selector: "#apply" },
    { type: "expect", selector: "p", text: "Sample", contrast: 4.5, minFont: 14, separateFrom: "#toggle" },
  ],
  motion: { trigger: "#toggle", target: "aside", windowMs: 850, property: "opacity", final: "1", reduced: true, minMs: 250 },
};
const html = `<!doctype html><meta charset="utf-8"><style>
body {background:white;color:#1d2735} aside {background:green;opacity:.1;width:90px;height:80px;transition:opacity 450ms}
@media (prefers-reduced-motion: reduce) { aside {transition:none} }
</style>
<input><button id="apply" onclick="document.querySelector('p').textContent=document.querySelector('input').value">Set</button>
<p>Initial</p><button id="toggle" onclick="document.querySelector('aside').style.opacity=1">Show</button><aside>Result</aside>`;

async function fixture(t, data = plan, content = html) {
  const dir = await mkdtemp(join(tmpdir(), "multica-browser-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  await mkdir(join(dir, "site"));
  await writeFile(join(dir, "site/index.html"), content);
  await writeFile(join(dir, "plan.json"), JSON.stringify(data));
  return dir;
}

test("missing assertions, invalid tolerance and unrelated revisions stop before launch", async (t) => {
  for (const bad of [{ ...plan, steps: [] }, { ...plan, baseline: 1 }, { ...plan, steps: [{ type: "eval" }] }]) {
    assert.equal((await inspect(await fixture(t, bad))).error, "plan");
  }
  assert.equal((await inspect(await fixture(t), "b".repeat(40))).error, "head");
});

test("desktop and mobile observe actual changes, settle and reduced motion", async (t) => {
  const out = await inspect(await fixture(t), plan.head);
  assert.equal(out.error, undefined);
  assert.deepEqual(out.probes.map((p) => p.width), [1366, 390]);
  for (const p of out.probes) {
    assert.equal(p.errors + p.overflow + p.violations, 0);
    assert.equal(p.assertions, 1);
    assert.equal(p.actions, 2);
    assert.equal(p.motion, "passed");
    assert.equal(p.reduced, "passed");
    assert.ok(p.frames >= 4 && p.changes > 1 && p.duration >= 250);
    assert.equal(p.images.length, 3);
    assert.notEqual(p.images[0], p.images[2]);
  }
});

test("pixel mismatch, JS exception, overflow, clipped targets and instant jumps fail", async (t) => {
  const dir = await fixture(t, { ...plan, baseline: 0 }, html.replace("450ms", "0ms")
    + '<script>throw new Error("sample")</script><style>p{color:white;width:600px}</style>');
  const pixel = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFgAI/ScL1WQAAAABJRU5ErkJggg==", "base64");
  for (const width of [1366, 390]) await writeFile(join(dir, width + ".png"), pixel);
  const out = await inspect(dir, plan.head);
  assert.equal(out.error, undefined);
  for (const p of out.probes) {
    assert.equal(p.difference, 1);
    assert.ok(p.errors > 0 && p.violations > 0);
    assert.equal(p.motion, "failed");
  }
  assert.ok(out.probes[1].overflow > 0);
});

test("same-size references compare actual pixels, including small channel deltas", async (t) => {
  const browser = await chromium.launch({
    executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined,
    chromiumSandbox: process.platform === "linux",
  });
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 100, height: 80 } });
  const image = async (color) => {
    await page.setContent('<style>body{margin:0}div{width:20px;height:40px;background:' + color + '}</style><div></div>');
    return page.screenshot();
  };
  const expected = await image("black");
  const blank = await browser.newPage();
  assert.equal((await imageReport(blank, expected, expected)).difference, 0);
  assert.equal((await imageReport(blank, await image("#080808"), expected)).difference, 0);
  assert.equal((await imageReport(blank, await image("red"), expected)).difference, 0.1);
});

test("a missing reference never falls back to an unguarded pass", async (t) => {
  const dir = await fixture(t, { ...plan, motion: null, baseline: 0 });
  assert.equal((await inspect(dir, plan.head)).error, "baseline");
});

test("preview requests cannot read arbitrary files or contact a remote service", async (t) => {
  const body = html + '<img src="https://invalid.invalid/pixel.png"><img src="/%2e%2e%2fplan.json">';
  const dir = await fixture(t, { ...plan, motion: null }, body);
  const out = await inspect(dir, plan.head);
  assert.equal(out.error, undefined);
  for (const p of out.probes) {
    assert.ok(p.errors > 0);
    assert.equal(p.motion, "off");
    assert.equal(p.images.length, 1);
  }
});
