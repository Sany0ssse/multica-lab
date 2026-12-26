import { afterEach, expect, it, vi } from "vitest";
import { ApiClient } from "./client";

afterEach(() => vi.unstubAllGlobals());
const upload = {
  id: "11111111-1111-4111-8111-111111111111",
  offset: 0,
  bytes: 5,
  chunk_bytes: 4,
};
const response = (value: unknown) =>
  new Response(JSON.stringify(value), {
    headers: { "Content-Type": "application/json" },
  });

it("rejects malformed local start acknowledgement", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(response({ accepted: "true" })),
  );
  await expect(
    new ApiClient("https://local.test").startLocalModel(upload.id),
  ).rejects.toThrow("not accepted");
});

it("does not send model bytes after a malformed upload declaration", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValue(response({ ...upload, chunk_bytes: 1024 ** 3 }));
  vi.stubGlobal("fetch", fetch);
  await expect(
    new ApiClient("https://local.test").importLocalModel(
      "Example",
      new Blob(["12345"]),
    ),
  ).rejects.toThrow("Invalid local model upload");
  expect(fetch).toHaveBeenCalledTimes(1);
});

it("uses bounded sequential chunks and cancels inconsistent progress", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(response(upload))
    .mockResolvedValueOnce(response({ ...upload, offset: 4 }))
    .mockResolvedValueOnce(response({ ...upload, offset: 4 }))
    .mockResolvedValueOnce(new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetch);
  const progress = vi.fn();
  await expect(
    new ApiClient("https://local.test").importLocalModel(
      "Example",
      new Blob(["12345"]),
      undefined,
      progress,
    ),
  ).rejects.toThrow("Invalid model upload progress");
  expect(fetch.mock.calls[1]![1].body.size).toBe(4);
  expect(fetch.mock.calls[2]![1].body.size).toBe(1);
  expect(fetch.mock.calls[3]![1].method).toBe("DELETE");
  expect(progress).toHaveBeenCalledWith(0.8);
});
