import { test, expect } from "@playwright/test";
import { createTestApi, loginAsDefault } from "./helpers";

test("requires evidence, persists a lesson and reuses it on a second issue", async ({ page }) => {
  const api = await createTestApi();
  try {
    await page.route("**/*", (route) => {
      const host = new URL(route.request().url()).hostname;
      return ["127.0.0.1", "localhost", "::1", "[::1]", ""].includes(host) ? route.continue() : route.abort();
    });
    const project = await api.createProject("Review sandbox");
    const first = await api.createIssue("Test distinct links", { status: "todo", project_id: project.id });
    const second = await api.createIssue("Test redirect handling", { status: "todo", project_id: project.id });
    const slug = await loginAsDefault(page);
    const panel = page.getByRole("button", { name: /Issue review/ }).locator("../..");
    const open = async (id: string) => {
      const loaded = page.waitForResponse((response) =>
        new URL(response.url()).pathname === `/api/issues/${id}/studio` && response.ok());
      await page.goto(`/${slug}/issues/${id}`, { waitUntil: "domcontentloaded" });
      // UUID links resolve to the issue key and remount the details view.
      await page.waitForURL(/\/issues\/[A-Z0-9]+-\d+$/i);
      await page.getByRole("button", { name: /Issue review/ }).click();
      await loaded;
      await expect(panel.getByText("Acceptance criteria")).toBeVisible();
    };
    const byName = (name: string) => panel.getByRole("button", { name, exact: true });
    const changeStatus = async () => {
      await page.getByText("Todo", { exact: true }).first().click();
      const request = page.waitForResponse((response) =>
        new URL(response.url()).pathname === `/api/issues/${first.id}` &&
        response.request().method() === "PUT");
      await page.getByText("Done", { exact: true }).first().click();
      return (await request).status();
    };

    await open(first.id);
    await panel.getByRole("tab", { name: "Research" }).click();
    await panel.getByLabel("Research question").fill("Which fixture should we check first?");
    await byName("Start research").click();
    await expect(byName("Choose agents")).toBeVisible();
    await byName("Choose agents").click();
    await expect(byName("Start agent runs")).toBeDisabled();
    await panel.getByRole("tab", { name: "Pipeline" }).click();
    await expect(panel.getByText("Three different agents with a runtime are required.")).toBeVisible();
    await panel.getByRole("tab", { name: "Checks" }).click();
    const rule = "Duplicate names receive different URLs";
    await panel.getByLabel("Acceptance criterion").fill(rule);
    await byName("Add").click();
    await panel.getByText(rule).click();
    await expect(byName("Pass")).toBeDisabled();
    await panel.getByRole("textbox", { name: "Evidence", exact: true }).fill("Both fixtures pointed to /atlas.");
    await byName("Fail").click();
    await expect(panel.getByText("Failed", { exact: true })).toBeVisible();
    expect(await changeStatus()).toBe(409);
    await expect(page.getByText("Todo", { exact: true }).first()).toBeVisible();

    await panel.getByText(rule).click();
    await panel.getByRole("textbox", { name: "Evidence", exact: true }).fill("The second fixture now points to /atlas-2.");
    await byName("Pass").click();
    await expect(panel.getByText("Criteria met")).toBeVisible();
    await panel.getByRole("tab", { name: "Lessons" }).click();
    const lesson = "Check redirects after a rename";
    await panel.getByLabel("Reusable lesson").fill(lesson);
    await panel.getByLabel("Supporting evidence").fill("An old link returned 404 in the fixture.");
    await byName("Propose lesson").click();
    await expect(byName("Approve")).toBeVisible();

    await open(second.id);
    await panel.getByRole("tab", { name: "Lessons" }).click();
    await expect(panel.getByText(lesson)).toHaveCount(0);
    await open(first.id);
    await expect(panel.getByText("Criteria met")).toBeVisible();
    await panel.getByRole("tab", { name: "Lessons" }).click();
    await byName("Approve").click();
    await expect(panel.getByText("Approved", { exact: true })).toBeVisible();
    expect(await changeStatus()).toBe(200);

    await open(second.id);
    await panel.getByRole("tab", { name: "Lessons" }).click();
    await expect(panel.getByRole("tabpanel", { name: "Lessons" }).getByText(lesson)).toBeVisible();
    await byName("Use as criterion").click();
    await expect(byName("Added")).toBeDisabled();
    await panel.getByRole("tab", { name: "Checks" }).click();
    await expect(panel.getByRole("tabpanel", { name: "Checks" }).getByText(lesson)).toBeVisible();
    await expect(panel.getByText("1 to verify")).toBeVisible();
  } finally {
    await api.cleanup();
  }
});
