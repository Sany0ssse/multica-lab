import { test, expect } from "@playwright/test";
import { createTestApi, loginAsDefault } from "./helpers";

// Only run on an isolated test server. The disposable model registry and the
// database retain this fixture until the test instance is discarded.
test("imports a GGUF header, edits its settings and leaves the runtime stopped", async ({ page }) => {
  test.skip(process.env.MULTICA_TEST_DISPOSABLE_MODEL_REGISTRY !== "1", "requires a disposable model registry");
  test.setTimeout(80000);
  const api = await createTestApi();
  try {
    await page.route("**/*", (route) => {
      const host = new URL(route.request().url()).hostname;
      return ["127.0.0.1", "localhost", "::1", "[::1]", ""].includes(host) ? route.continue() : route.abort();
    });
    const slug = await loginAsDefault(page);
    await page.goto(`/${slug}/runtimes`, { waitUntil: "domcontentloaded" });
    const panel = page.getByRole("region", { name: "Local models" });
    await panel.getByRole("button", { name: "Add model" }).click();
    const modal = page.getByRole("dialog");
    const file = Buffer.alloc(24);
    file.write("GGUF");
    file.writeUInt32LE(3, 4);
    const name = "Test header " + Date.now();
    await modal.locator('input[type="file"]').setInputFiles({
      name: "header.gguf", mimeType: "application/octet-stream", buffer: file,
    });
    await modal.getByLabel("Model name").fill(name);
    await modal.getByRole("button", { name: "Import model" }).click();
    await expect(modal).not.toBeVisible();
    const row = panel.getByText(name, { exact: true }).locator("xpath=ancestor::div[.//button][1]");
    await expect(row.getByText("Stopped")).toBeVisible();
    await row.getByRole("button", { name: "Model settings" }).click();
    await modal.getByLabel("Context length (tokens)").fill("8192");
    await modal.getByLabel("Model name").fill(name + " updated");
    await modal.getByRole("button", { name: "Save" }).click();
    await expect(modal).not.toBeVisible();
    await page.reload();
    await expect(panel.getByText(name + " updated")).toBeVisible();
    await panel.getByText(name + " updated").locator("xpath=ancestor::div[.//button][1]")
      .getByRole("button", { name: "Model settings" }).click();
    await expect(modal.getByLabel("Context length (tokens)")).toHaveValue("8192");
  } finally {
    await api.cleanup();
  }
});
