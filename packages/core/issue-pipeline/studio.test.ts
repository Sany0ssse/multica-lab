// @vitest-environment node
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClient } from "../api/client";
import { StudioSchema, type Studio, type StudioCommand } from "./studio";

const observed = {
  id: "c1", text: "Check an empty export", result: "pass", evidence: "One header row",
  at: "2026-09-10T11:00:00Z", scope: "scope-a",
} as const;
const source = {
  id: "l1", text: "Test a blank file", evidence: "Found a missing header",
  approved: true, project_id: "project", issue_id: "source", number: 7, title: "CSV import",
} as const;
const check = { name: "export", status: "passed" };
const pull = { repo: "team/app", number: 9, head: "abcd1234", status: "passed", checks: [check] };
const research = {
  mode: "quick", brief: "Compare exports", status: "collect", round: "A", revision: 0, entries: [],
} as const;
const data: Studio = {
  version: 3, scope: "scope-a", ready: true, criteria: [observed], research: null,
  lessons: [], library: [source], prompt: "", ci: { status: "passed", pulls: [pull] },
};

afterEach(() => { vi.unstubAllGlobals(); });

describe("issue studio response boundary", () => {
  it("keeps historical rosters readable and requires separate roles in the 18-agent format", () => {
    const ids = Array.from({ length: 18 }, (_, i) => "agent-" + i);
    const plan = {
      status: "running", operator_id: "owner", contributor_ids: ids, synthesis_agent_id: "lead",
      reviewer_id: "review", fallback_reviewer_id: "reserve", decision_agent_id: "decision", steps: 1,
    };
    const parse = (overrides = {}, mode = "full") => StudioSchema.safeParse({
      ...data, research: { ...research, mode, flow: { ...plan, ...overrides } },
    }).success;
    expect(parse()).toBe(true);
    expect(parse({ contributor_ids: ids.slice(0, 3), synthesis_agent_id: undefined, decision_agent_id: ids[1] })).toBe(true);
    for (const invalid of [
      { contributor_ids: ids.slice(0, 17) }, { contributor_ids: [...ids.slice(0, 17), ids[0]] },
      { synthesis_agent_id: undefined }, { synthesis_agent_id: ids[1] }, { decision_agent_id: ids[14] },
      { reviewer_id: "lead" }, { fallback_reviewer_id: "review" },
    ]) expect(parse(invalid)).toBe(false);
    expect(parse({}, "quick")).toBe(false);
  });
  it("preserves current evidence, approved references and extra server fields safely", () => {
    const view = {
      ...data,
      ci: { status: "passed", pulls: [{ ...pull, checks: [
        check, { name: "optional", status: "skipped" }, { name: "notice", status: "neutral" },
      ] }] },
    };
    expect(StudioSchema.parse({ ...view, future: true })).toEqual(view);
  });

  it("allows an unevaluated plan and keeps stale evidence for rechecking", () => {
    const view = {
      ...data, ready: false, scope: "scope-b", research, prompt: "Fresh assignment",
      criteria: [observed, { ...observed, id: "c2", result: "open", evidence: "", scope: "", at: "" }],
      ci: { status: "unlinked", pulls: [] },
    };
    expect(StudioSchema.parse(view)).toEqual(view);
  });

  it("reports linked check failures independently of fully met manual criteria", () => {
    const ci = { status: "failed", pulls: [
      pull,
      { ...pull, number: 10, status: "stale", checks: [] },
      { ...pull, number: 11, status: "failed", checks: [{ ...check, status: "failed" }] },
    ] };
    expect(StudioSchema.parse({ ...data, ci }).ci).toEqual(ci);
    expect(StudioSchema.safeParse({ ...data, ci: { ...ci, status: "stale" } }).success).toBe(false);
  });

  it.each<[string, Record<string, unknown>]>([
    ["no scope", { scope: "" }],
    ["negative edit version", { version: -1 }],
    ["fractional edit version", { version: 0.5 }],
    ["string readiness", { ready: "true" }],
    ["missing criteria", { criteria: null }],
    ["unknown verdict", { criteria: [{ ...observed, result: "done" }] }],
    ["empty evidence for a pass", { criteria: [{ ...observed, evidence: "  " }] }],
    ["pass without scope", { ready: false, criteria: [{ ...observed, scope: "" }] }],
    ["ready with an outdated pass", { scope: "scope-b" }],
    ["ready with an open check", { criteria: [{ ...observed, result: "open", scope: "", evidence: "", at: "" }] }],
    ["unapproved library suggestion", { library: [{ ...source, approved: false }] }],
    ["incomplete library source", { library: [{ ...source, number: null }] }],
    ["unknown research stage", { research: { ...research, status: "done" } }],
    ["malformed research evidence", { research: { ...research, entries: [{ kind: "collect" }] } }],
    ["unknown CI outcome", { ci: { status: "green", pulls: [] } }],
  ])("rejects %s", (_, overrides) => {
    expect(StudioSchema.safeParse({ ...data, ...overrides }).success).toBe(false);
  });

  it.each([
    ["no linked pull", []],
    ["pending pull", [pull, { ...pull, number: 10, status: "pending" }]],
    ["missing commit", [{ ...pull, head: "" }]],
    ["no checks", [{ ...pull, checks: [] }]],
    ["unnamed check", [{ ...pull, checks: [{ ...check, name: "  " }] }]],
    ["skips alone", [{ ...pull, checks: [{ ...check, status: "skipped" }] }]],
    ["neutral alone", [{ ...pull, checks: [{ ...check, status: "neutral" }] }]],
    ["failed sibling", [{ ...pull, checks: [check, { name: "lint", status: "failed" }] }]],
    ["pending sibling", [{ ...pull, checks: [check, { name: "lint", status: "pending" }] }]],
  ])("does not accept passed CI with %s", (_, pulls) => {
    expect(StudioSchema.safeParse({ ...data, ci: { status: "passed", pulls } }).success).toBe(false);
  });
});

describe("issue studio transport", () => {
  const client = new ApiClient("https://example.test");
  const reset: StudioCommand = { action: "reset", version: 2, scope: "scope-a" };

  it("reads a scoped prompt and sends a versioned reset without dropping other issue data", async () => {
    const current = { ...data, version: 2, research, prompt: "Read this" };
    const fetch = vi.fn().mockResolvedValueOnce(Response.json(current)).mockResolvedValueOnce(Response.json(data));
    vi.stubGlobal("fetch", fetch);
    expect(await client.issueStudio("ws", "a/b", "uk")).toEqual(current);
    expect(fetch.mock.calls[0]?.[0]).toBe("https://example.test/api/issues/a%2Fb/studio?lang=uk");
    expect(fetch.mock.calls[0]?.[1].body).toBeUndefined();
    expect(await client.issueStudio("ws", "a/b", "uk", reset)).toEqual(data);
    expect(fetch.mock.calls[1]?.[1].method).toBe("POST");
    expect(JSON.parse(fetch.mock.calls[1]?.[1].body)).toEqual(reset);
    for (const [, init] of fetch.mock.calls) {
      const headers = new Headers(init.headers);
      expect(headers.get("X-Workspace-ID")).toBe("ws");
      expect(headers.get("X-Workspace-Slug")).toBe("");
    }
  });

  it("routes an explicit agent selection to the flow command and carries both revisions", async () => {
    const request = { action: "start", contributor_ids: ["a"], reviewer_id: "r", fallback_reviewer_id: "f" } as const;
    const flow = { status: "running", operator_id: "owner", contributor_ids: ["a"], reviewer_id: "r", fallback_reviewer_id: "f", steps: 1 };
    const response = { ...data, research: { ...research, flow } };
    const fetch = vi.fn().mockResolvedValueOnce(Response.json(response));
    vi.stubGlobal("fetch", fetch);
    expect(await client.issueStudio("ws", "i", "en", {
      action: "flow", request: { ...request, contributor_ids: ["a"] }, revision: 0, version: 2, scope: data.scope,
    })).toEqual(response);
    const [url, init] = fetch.mock.calls[0]!;
    expect(url).toBe("https://example.test/api/issues/i/studio/research/flow?lang=en");
    expect(init.method).toBe("POST");
    expect(JSON.parse(init.body)).toEqual({ ...request, revision: 0, version: 2, scope: data.scope });
    expect(StudioSchema.safeParse({ ...data, research: { ...research, flow: { ...flow, status: "future" } } }).success).toBe(false);
  });

  it("rejects malformed read and write responses even with HTTP success", async () => {
    const fetch = vi.fn().mockResolvedValueOnce(Response.json({ ready: true }))
      .mockResolvedValueOnce(Response.json({ ...data, criteria: null }));
    vi.stubGlobal("fetch", fetch);
    await expect(client.issueStudio("ws", "i", "en")).rejects.toThrow(/studio response/i);
    await expect(client.issueStudio("ws", "i", "en", reset)).rejects.toThrow(/studio response/i);
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it.each([409, 503])("surfaces HTTP %i without replaying a write", async (status) => {
    const fetch = vi.fn().mockResolvedValue(Response.json({ error: "Cannot apply change" }, { status }));
    vi.stubGlobal("fetch", fetch);
    await expect(client.issueStudio("ws", "i", "en", reset)).rejects.toMatchObject({ status, message: "Cannot apply change" });
    expect(fetch).toHaveBeenCalledOnce();
  });
});
