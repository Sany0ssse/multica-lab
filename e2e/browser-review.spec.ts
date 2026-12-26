import { test, expect } from "@playwright/test";
import { mkdir, rm, writeFile } from "node:fs/promises";
import { isAbsolute, join } from "node:path";
import { createTestApi, loginAsDefault } from "./helpers";

// Run against a disposable E2E instance sharing the runner's local plan root.
// No model, daemon, GitHub service or external site is involved.
test("observes motion on two viewports and blocks completion after an edit", async ({ page }) => {
  const root = process.env.MULTICA_BROWSER_PLANS ?? "";
  test.skip(!isAbsolute(root) || !process.env.MULTICA_BROWSER_RUNNER, "requires an isolated local preview worker");
  test.setTimeout(120000);
  const api = await createTestApi();
  let created: string | undefined;
  try {
    await page.route("**/*", (route) => {
      const host = new URL(route.request().url()).hostname;
      return ["127.0.0.1", "localhost", "::1", "[::1]", ""].includes(host) ? route.continue() : route.abort();
    });
    const issue = await api.createIssue("Preview layout", { status: "todo" });
    const slug = await loginAsDefault(page);
    const workspace = (await api.getWorkspaces()).find((w) => w.slug === slug);
    if (!workspace || ![workspace.id, issue.id].every((id) => /^[\da-f-]{36}$/i.test(id))) {
      throw new Error("Missing test identifiers");
    }
    const parent = join(root, workspace.id);
    const dir = join(parent, issue.id);
    await mkdir(parent, { recursive: true });
    await mkdir(dir);
    created = dir;
    await mkdir(join(dir, "site"));
    await writeFile(join(dir, "site", "index.html"), `<!doctype html>
      <style>aside {opacity:.1; transition:opacity .45s}
        @media(prefers-reduced-motion:reduce){aside{transition:none}}</style>
      <button onclick="document.querySelector('aside').style.opacity=1">Preview</button>
      <aside>Visible</aside>`);
    await writeFile(join(dir, "plan.json"), JSON.stringify({
      steps: [{ type: "expect", selector: "button", text: "Preview", minWidth: 32 }],
      motion: { trigger: "button", target: "aside", windowMs: 950, property: "opacity", final: "1", reduced: true },
    }));
    await page.goto(`/${slug}/issues/${issue.id}`, { waitUntil: "domcontentloaded" });
    await page.waitForURL(/\/issues\/[A-Z0-9]+-\d+$/i);
    await page.getByRole("button", { name: /Issue review/ }).click();
    const card = page.getByRole("region", { name: "Browser checks" });
    await card.getByRole("button", { name: "Require & run checks" }).click();
    await expect(card.getByRole("status")).toHaveText("Passed", { timeout: 95000 });
    await expect(card.getByRole("img")).toHaveCount(6);
    await api.updateIssue(issue.id, { title: "Preview changed" });
    await page.getByRole("button", { name: "Refresh", exact: true }).first().click();
    await expect(card.getByRole("status")).toHaveText("Outdated");
    await expect(api.updateIssue(issue.id, { status: "done" })).rejects.toThrow(/update issue failed: 4/);
    await card.getByRole("button", { name: "Remove requirement" }).click();
    await card.getByRole("button", { name: "Remove checks and evidence" }).click();
    await expect(card.getByRole("button", { name: "Require & run checks" })).toBeVisible();
    await api.updateIssue(issue.id, { status: "done" });
  } finally {
    if (created) await rm(created, { recursive: true, force: true });
    await api.cleanup();
  }
});
