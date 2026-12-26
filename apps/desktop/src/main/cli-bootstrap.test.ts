// @vitest-environment node
// Modified by Multica community fork contributors.
import { afterEach, expect, it, vi } from "vitest";
import { net } from "electron";
import { ensureManagedCli } from "./cli-bootstrap";

vi.mock("electron", () => ({
  app: { getPath: () => "/test/user-data" },
  net: { fetch: vi.fn() },
}));

afterEach(() => {
  vi.unstubAllEnvs();
  vi.clearAllMocks();
});

it.each([undefined, "Multica-AI/Multica", "a/../b"])(
  "refuses to contact a default or invalid release source (%s)",
  async (repo) => {
    vi.stubEnv("MULTICA_RELEASE_REPOSITORY", repo);
    await expect(ensureManagedCli({ forceInstall: true })).rejects.toThrow("this checkout");
    expect(net.fetch).not.toHaveBeenCalled();
  },
);

it("queries the explicitly configured fork's checksums first", async () => {
  vi.stubEnv("MULTICA_RELEASE_REPOSITORY", "community/fork");
  vi.mocked(net.fetch).mockResolvedValueOnce(new Response("", { status: 404 }));
  await expect(ensureManagedCli({ forceInstall: true })).rejects.toThrow("checksums.txt");
  expect(net.fetch).toHaveBeenCalledExactlyOnceWith(
    "https://github.com/community/fork/releases/latest/download/checksums.txt",
    { redirect: "follow" },
  );
});
