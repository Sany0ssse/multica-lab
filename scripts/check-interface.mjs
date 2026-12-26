// Trusted local runner. Inputs come exclusively from an operator-staged static
// build and plan. Never execute commands, scripts or URLs from an issue.
import { chromium } from "@playwright/test";
import { readFile, realpath, stat } from "node:fs/promises";
import { resolve, extname, sep } from "node:path";
import { pathToFileURL } from "node:url";

const origin = "https://preview.invalid";
const types = {
  ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript",
  ".css": "text/css", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
  ".svg": "image/svg+xml", ".woff2": "font/woff2", ".json": "application/json",
  ".webp": "image/webp", ".ico": "image/x-icon", ".avif": "image/avif",
};
function requirePlan(condition) {
  if (!condition) throw new Error("plan");
}
async function localFile(dir, name, limit = 8 << 20) {
  const root = await realpath(dir);
  const target = await realpath(resolve(root, name));
  requirePlan(target.startsWith(root + sep));
  const info = await stat(target);
  requirePlan(info.isFile() && info.size <= limit);
  return readFile(target);
}

function validate(plan) {
  const selector = (s) => typeof s === "string" && s.trim() && s.length <= 256;
  const number = (v, min, max) => Number.isInteger(v) && v >= min && v <= max;
  requirePlan(plan && typeof plan === "object" && Array.isArray(plan.steps) && plan.steps.length <= 30);
  for (const step of plan.steps) {
    requirePlan(selector(step.selector) && ["click", "fill", "hover", "press", "expect"].includes(step.type));
    if (["fill", "press"].includes(step.type)) requirePlan(typeof step.value === "string" && step.value.length <= 512);
    if (step.type === "expect") {
      requirePlan(step.text == null || selector(step.text));
      for (const key of ["minWidth", "minHeight", "minFont"]) {
        requirePlan(step[key] == null || number(step[key], 1, 2000));
      }
      requirePlan(step.contrast == null || (Number.isFinite(step.contrast) && step.contrast >= 1 && step.contrast <= 21));
      requirePlan(step.separateFrom == null || selector(step.separateFrom));
    }
  }
  requirePlan(plan.steps.some((s) => s.type === "expect"));
  const m = plan.motion;
  if (m != null) {
    requirePlan(selector(m.trigger) && selector(m.target) && number(m.windowMs, 300, 4000));
    requirePlan(selector(m.property) && selector(m.final) && typeof m.reduced === "boolean");
    requirePlan(m.minMs == null || number(m.minMs, 1, m.windowMs));
  }
  if (plan.baseline != null) requirePlan(Number.isFinite(plan.baseline) && plan.baseline >= 0 && plan.baseline <= 0.1);
}

// Resolve only files beneath site/. Chromium sees no app cookies, real origin,
// external fonts, service workers or backend. Unexpected traffic fails the run.
async function openSite(browser, dir, viewport, probe, reduced = false) {
  const context = await browser.newContext({
    viewport, serviceWorkers: "block", acceptDownloads: false, reducedMotion: reduced ? "reduce" : "no-preference",
    colorScheme: "light", locale: "en-US", timezoneId: "UTC", deviceScaleFactor: 1,
  });
  const page = await context.newPage();
  const fail = () => { probe.errors++; };
  page.setDefaultTimeout(2000);
  page.on("pageerror", fail);
  page.on("console", (msg) => { if (msg.type() === "error") fail(); });
  page.on("dialog", async (dialog) => { fail(); await dialog.dismiss(); });
  page.on("popup", async (child) => { fail(); await child.close(); });
  await context.routeWebSocket("**/*", (socket) => { fail(); void socket.close(); });
  let count = 0;
  await context.route("**/*", async (route) => {
    try {
      const url = new URL(route.request().url());
      requirePlan(++count <= 200 && route.request().method() === "GET" && url.origin === origin);
      const name = decodeURIComponent(url.pathname.slice(1)) || "index.html";
      const contentType = types[extname(name).toLowerCase()];
      requirePlan(contentType && !/[\\:\x00]/.test(name) && !name.split("/").includes(".."));
      const body = await localFile(resolve(dir, "site"), name);
      await route.fulfill({ contentType, body, headers: {
        "Content-Security-Policy": "default-src 'self' data: blob:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-src 'none'; form-action 'self'; object-src 'none'; base-uri 'none'",
      } });
    } catch { fail(); await route.abort().catch(() => {}); }
  });
  await page.goto(origin + "/", { timeout: 8000 });
  await page.evaluate(() => document.fonts.ready);
  return page;
}

async function exercise(page, steps, probe) {
  for (const step of steps) {
    const element = page.locator("css=" + step.selector);
    try {
      await element.waitFor({ state: "visible" });
      if (step.type === "expect") {
        probe.assertions++;
        if (step.text != null) {
          await page.waitForFunction(({ selector, text }) =>
            document.querySelector(selector)?.textContent?.includes(text), step);
        }
        const ok = await element.evaluate((el, rule) => {
          const box = el.getBoundingClientRect();
          const style = getComputedStyle(el);
          if (box.left < -1 || box.right > innerWidth + 1 || box.width < (rule.minWidth ?? 1)
            || box.height < (rule.minHeight ?? 1) || parseFloat(style.fontSize) < (rule.minFont ?? 1)
            || +style.opacity === 0 || (rule.noClip && (el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 1))) return false;
          if (rule.separateFrom) {
            const rect = document.querySelector(rule.separateFrom)?.getBoundingClientRect();
            if (!rect || (box.right > rect.left && rect.right > box.left && box.top < rect.bottom && rect.top < box.bottom)) return false;
          }
          if (rule.contrast) {
            const lum = (color) => {
              const rgb = color.match(/^rgb\((\d+), (\d+), (\d+)\)$/);
              if (!rgb) return NaN;
              const [r, g, b] = rgb.slice(1).map((v) => +v / 255).map((v) => v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
              return r * 0.2126 + g * 0.7152 + b * 0.0722;
            };
            let bg = "rgb(255, 255, 255)";
            for (let node = el; node; node = node.parentElement) {
              const s = getComputedStyle(node);
              if (s.backgroundImage !== "none" || +s.opacity !== 1) return false;
              if (s.backgroundColor !== "rgba(0, 0, 0, 0)") { bg = s.backgroundColor; break; }
            }
            const a = lum(style.color), b = lum(bg);
            return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05) >= rule.contrast;
          }
          return true;
        }, step);
        if (!ok) probe.violations++;
      } else {
        if (step.type === "fill") await element.fill(step.value);
        if (step.type === "press") await element.press(step.value);
        if (step.type === "click") await element.click();
        if (step.type === "hover") await element.hover();
        probe.actions++;
      }
    } catch { probe.errors++; }
  }
  probe.overflow = Math.max(probe.overflow, await page.evaluate(() => Math.max(0, document.documentElement.scrollWidth - innerWidth)));
}

async function measureMotion(page, m, capture) {
  await page.locator("css=" + m.trigger).scrollIntoViewIfNeeded();
  const target = page.locator("css=" + m.target);
  await target.waitFor({ state: "visible" });
  // Install the sampler before the click. All measurements are compositor-time
  // observations. A stationary element, a one-step jump or a loop must fail.
  await target.evaluate((node, rule) => {
    const read = () => getComputedStyle(node).getPropertyValue(rule.property).trim();
    window.__motionTrace = new Promise((resolve) => {
      document.querySelector(rule.trigger).addEventListener("click", () => {
        const first = performance.now(), values = [read()];
        let changes = 0, last = first;
        function sample() {
          const at = performance.now();
          const value = read();
          if (value !== values.at(-1)) { changes++; last = at; }
          values.push(value);
          if (at - first < rule.windowMs) return requestAnimationFrame(sample);
          const settled = at - last >= 60 && value === rule.final;
          resolve({
            frames: values.length, changes, duration: Math.round(last - first),
            passed: settled && new Set(values).size >= 3 && last - first >= (rule.minMs ?? 1),
            quiet: settled && changes <= 1,
          });
        }
        requestAnimationFrame(sample);
      }, { capture: true, once: true });
    });
  }, m);
  await page.locator("css=" + m.trigger).click();
  if (capture) {
    await new Promise((done) => setTimeout(done, Math.round(m.windowMs / 4)));
    await capture();
  }
  const measurement = await page.evaluate((ms) => Promise.race([
    window.__motionTrace,
    new Promise((resolve) => setTimeout(() => resolve(null), ms + 1000)),
  ]), m.windowMs);
  if (!measurement) throw new Error("motion");
  if (capture) await capture();
  return measurement;
}

// Decode the reference and the actual screenshot outside the preview context.
// Keep small, issue-private contact images. Never pass a reference to site JS.
export async function imageReport(blank, bytes, baseline) {
  return blank.evaluate(async ([actual, reference]) => {
    const decode = async (data) => {
      const image = new Image();
      image.src = "data:image/png;base64," + data;
      await image.decode();
      return image;
    };
    const source = await decode(actual);
    const canvas = document.createElement("canvas");
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    let difference;
    if (reference) {
      const other = await decode(reference);
      canvas.width = source.width;
      canvas.height = source.height;
      if (source.width !== other.width || source.height !== other.height) {
        difference = 1;
      } else {
        const pixels = (im) => {
          ctx.clearRect(0, 0, canvas.width, canvas.height);
          ctx.drawImage(im, 0, 0);
          return ctx.getImageData(0, 0, canvas.width, canvas.height).data;
        };
        const a = pixels(source), b = pixels(other);
        let changed = 0;
        for (let i = 0; i < a.length; i += 4) {
          if (Math.abs(a[i] - b[i]) > 8 || Math.abs(a[i + 1] - b[i + 1]) > 8 ||
            Math.abs(a[i + 2] - b[i + 2]) > 8 || Math.abs(a[i + 3] - b[i + 3]) > 8) changed++;
        }
        difference = changed / (canvas.width * canvas.height);
      }
    }
    const scale = Math.min(640 / source.width, 760 / source.height);
    canvas.width = Math.floor(source.width * scale);
    canvas.height = Math.floor(source.height * scale);
    ctx.drawImage(source, 0, 0, canvas.width, canvas.height);
    let image;
    for (const q of [0.85, 0.65, 0.4, 0.2]) {
      image = canvas.toDataURL("image/jpeg", q).split(",")[1];
      if (image.length < 130000) break;
    }
    return { difference, image };
  }, [bytes.toString("base64"), baseline?.toString("base64")]);
}

async function checkSize(browser, blank, dir, plan, width, height) {
  const probe = { width, height, actions: 0, assertions: 0, errors: 0, overflow: 0, violations: 0,
    tolerance: plan.baseline ?? 0, frames: 0, changes: 0, duration: 0, motion: "off", reduced: "off", images: [] };
  const page = await openSite(browser, dir, { width, height }, probe);
  await exercise(page, plan.steps, probe);
  const bytes = await page.screenshot();
  const reference = plan.baseline == null ? null : await localFile(dir, width + ".png").catch(() => { throw new Error("baseline"); });
  const result = await imageReport(blank, bytes, reference);
  probe.difference = result.difference;
  probe.images.push(result.image);
  if (plan.motion) {
    probe.motion = "failed";
    const shots = [];
    try {
      const measure = await measureMotion(page, plan.motion, async () => { shots.push(await page.screenshot()); });
      probe.frames = measure.frames;
      probe.changes = measure.changes;
      probe.duration = measure.duration;
      probe.motion = measure.passed ? "passed" : "failed";
    } catch { probe.errors++; }
    for (const shot of shots) probe.images.push((await imageReport(blank, shot)).image);
    probe.overflow = Math.max(probe.overflow, await page.evaluate(() => document.documentElement.scrollWidth - innerWidth));
    if (plan.motion.reduced) {
      const less = await openSite(browser, dir, { width, height }, probe, true);
      probe.reduced = "failed";
      const shadow = { errors: 0, assertions: 0, actions: 0, overflow: 0, violations: 0 };
      await exercise(less, plan.steps, shadow);
      const reduced = await measureMotion(less, plan.motion).catch(() => null);
      if (reduced?.quiet && !shadow.errors && !shadow.violations && !shadow.overflow) probe.reduced = "passed";
      await less.context().close();
    }
  }
  await page.context().close();
  return probe;
}

export async function inspect(dir, head = "") {
  let plan;
  try {
    plan = JSON.parse(await localFile(dir, "plan.json", 65536));
    validate(plan);
    if ((plan.head ?? "") !== head) return { error: "head" };
  } catch { return { error: "plan" }; }
  const browser = await chromium.launch({
    executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined,
    chromiumSandbox: process.platform === "linux",
    args: ["--disable-background-networking", "--host-resolver-rules=MAP * ~NOTFOUND", "--force-webrtc-ip-handling-policy=disable_non_proxied_udp"],
  });
  try {
    const blank = await browser.newPage();
    const probes = [];
    for (const [width, height] of [[1366, 820], [390, 844]]) probes.push(await checkSize(browser, blank, dir, plan, width, height));
    return { head, probes };
  } catch (e) {
    return { error: ["plan", "baseline"].includes(e.message) ? e.message : "runner" };
  } finally { await browser.close(); }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const result = await inspect(process.argv[2], process.argv[3]).catch(() => ({ error: "runner" }));
  process.stdout.write(JSON.stringify(result));
}
