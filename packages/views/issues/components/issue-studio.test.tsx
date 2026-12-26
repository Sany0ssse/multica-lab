import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import userEvent from "@testing-library/user-event";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { api } from "@multica/core/api";
import type { Studio, StudioCommand } from "@multica/core/issue-pipeline";
import { IssueStudio } from "./issue-studio";

// The API boundary matrix lives in core/issue-pipeline/studio.test.ts.
// Keep the real useStudio query, cache, mutations, form controls and research tab.
vi.mock("@multica/core/api", () => ({ api: {
  issueStudio: vi.fn(), listMembers: vi.fn(), listAgents: vi.fn(), listRuntimes: vi.fn(),
} }));
vi.mock("@multica/core/auth", () => {
  const state = { user: { id: "operator" } };
  return { useAuthStore: Object.assign((select: (s: typeof state) => unknown) => select(state), { getState: () => state }) };
});

const pipeline = {
  stage: "needs_human", executor_id: "a", reviewer_id: "b", fixer_id: "c", operator_id: "operator", attempt: 1,
  started_at: "2026-09-10T11:00:00Z", reason: "Confirm the current change",
} as const;

const openCheck = { id: "c", text: "Export a blank file", result: "open", evidence: "", scope: "", at: "" } as const;
const passed = {
  ...openCheck, result: "pass", evidence: "One header row", scope: "scope-a", at: "2026-09-10T11:00:00Z",
} as const;
const initial: Studio = {
  can_manage_lessons: true, version: 3, scope: "scope-a", criteria: [], ready: true, prompt: "", research: null,
  lessons: [], library: [], ci: { status: "unlinked", pulls: [] },
};
const issue = { issueId: "issue", wsId: "workspace", title: "Test exports", closed: false };
const studioKey = ["issue-studio", issue.wsId, issue.issueId, "en", "project"];
const clients: QueryClient[] = [];
const button = (name: string | RegExp) => screen.getByRole("button", { name });
const field = (name: string) => screen.getByRole("textbox", { name });
function fill(name: string, value: string) {
  fireEvent.change(field(name), { target: { value } });
}
function tab(name: string) {
  const trigger = screen.getByRole("tab", { name });
  fireEvent.click(trigger);
  expect(trigger).toHaveAttribute("aria-selected", "true");
}
function deferred() {
  let resolve!: (value: Studio) => void;
  const promise = new Promise<Studio>((done) => { resolve = done; });
  return { promise, resolve };
}

async function mount(view: Studio = initial, locale = "en", projectId: string | null = "project") {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, retryDelay: 1 } } });
  clients.push(client);
  let current = view;
  const read = vi.fn(async () => current);
  const write = vi.fn<(command: StudioCommand) => Promise<Studio>>();
  const onDelegate = vi.fn();
  vi.mocked(api.listMembers).mockResolvedValue([{ user_id: "operator", role: "member" }] as never);
  vi.mocked(api.listAgents).mockResolvedValue([]);
  vi.mocked(api.listRuntimes).mockResolvedValue([]);
  vi.mocked(api.issueStudio).mockImplementation(async (_wsId, _id, _locale, command) => {
    if (!command) return read();
    current = await write(command);
    return current;
  });
  render(<QueryClientProvider client={client}>
    <IssueStudio {...issue} locale={locale} projectId={projectId} onDelegate={onDelegate} />
  </QueryClientProvider>);
  const toggle = button(/Issue review|Перевірка завдання/);
  expect(toggle).toHaveAttribute("aria-expanded", "false");
  expect(api.issueStudio).not.toHaveBeenCalled();
  fireEvent.click(toggle);
  await screen.findByRole("heading", { name: /Acceptance criteria|Критерії приймання/ });
  return { client, read, write, onDelegate, toggle };
}

afterEach(() => {
  cleanup();
  clients.splice(0).forEach((client) => client.clear());
  vi.resetAllMocks();
});

it("loads the Ukrainian issue, preserves drafts across tabs and refreshes the studio and pipeline", async () => {
  const { toggle, read } = await mount(initial, "uk-UA");
  expect(api.issueStudio).toHaveBeenCalledWith(issue.wsId, issue.issueId, "uk", undefined, expect.any(AbortSignal));
  expect(toggle).toHaveTextContent("Перевірки й дослідження");
  fill("Критерій приймання", "Чистий експорт");
  tab("Уроки");
  fill("Урок для команди", "Зберегти заголовок");
  tab("Дослідження");
  expect(field("Питання дослідження")).toHaveValue(issue.title);
  tab("Конвеєр");
  expect(screen.getByRole("heading", { name: "Виконання з незалежною перевіркою" })).toBeVisible();
  tab("Уроки");
  expect(field("Урок для команди")).toHaveValue("Зберегти заголовок");
  tab("Перевірки");
  expect(field("Критерій приймання")).toHaveValue("Чистий експорт");
  fireEvent.click(toggle);
  await waitFor(() => expect(screen.queryByRole("tablist")).toBeNull());
  fireEvent.click(toggle);
  await waitFor(() => expect(button("Оновити")).toBeEnabled());
  const readsBeforeRefresh = read.mock.calls.length;
  read.mockResolvedValueOnce({ ...initial, version: 4, ready: false, criteria: [openCheck] });
  fireEvent.click(button("Оновити"));
  await waitFor(() => expect(toggle).toHaveTextContent("Перевірити · 1"));
  expect(read).toHaveBeenCalledTimes(readsBeforeRefresh + 1);
  expect(field("Критерій приймання")).toHaveValue("Чистий експорт");
});

it("holds an addition until its response, prevents duplicates and records only explicit evidence", async () => {
  const { write, toggle } = await mount();
  const gate = deferred();
  write.mockReturnValueOnce(gate.promise);
  expect(toggle).not.toHaveTextContent("Criteria met");
  expect(button("Add")).toBeDisabled();
  fill("Acceptance criterion", "  " + openCheck.text + " ");
  const form = field("Acceptance criterion").closest("form")!;
  fireEvent.submit(form);
  fireEvent.submit(form);
  await waitFor(() => expect(write).toHaveBeenCalledOnce());
  expect(write).toHaveBeenCalledWith({ action: "add", text: openCheck.text, version: 3, scope: "scope-a" });
  expect(button("Add")).toBeDisabled();
  expect(field("Acceptance criterion")).toBeDisabled();
  expect(button("Refresh")).toBeDisabled();
  expect(screen.queryByText(openCheck.text)).toBeNull();
  gate.resolve({ ...initial, version: 4, ready: false, criteria: [openCheck] });
  fireEvent.click(await screen.findByRole("button", { name: /Export a blank file.*Review/ }));
  expect(field("Acceptance criterion")).toHaveValue("");
  fill("Evidence", "    ");
  expect(button("Pass")).toBeDisabled();
  expect(button("Fail")).toBeDisabled();
  fill("Evidence", "  One header row  ");
  write.mockResolvedValueOnce({ ...initial, version: 5, criteria: [passed] });
  fireEvent.click(button("Pass"));
  await waitFor(() => expect(toggle).toHaveTextContent("Criteria met"));
  expect(write).toHaveBeenCalledTimes(2);
  expect(write).toHaveBeenLastCalledWith({
    action: "evaluate", id: "c", result: "pass", evidence: passed.evidence, version: 4, scope: "scope-a",
  });
  expect(screen.getByText("1 / 1")).toBeVisible();
});

it("keeps a stale pass out of the total, requires new evidence and confirms removal", async () => {
  const stale = { ...initial, scope: "scope-b", ready: false, criteria: [passed] };
  const { write, toggle } = await mount(stale);
  expect(toggle).toHaveTextContent("1 to verify");
  expect(screen.getByText("0 / 1")).toBeVisible();
  fireEvent.click(button(/Export a blank file.*Review again/));
  expect(screen.getByText(passed.evidence)).toBeVisible();
  expect(field("Evidence")).toHaveValue("");
  expect(button("Pass")).toBeDisabled();
  const failed = { ...passed, scope: stale.scope, result: "fail", evidence: "Header missing" } as const;
  write.mockResolvedValueOnce({ ...stale, version: 4, criteria: [failed] });
  fill("Evidence", failed.evidence);
  fireEvent.click(button("Fail"));
  fireEvent.click(await screen.findByRole("button", { name: /Export a blank file.*Failed/ }));
  expect(write).toHaveBeenCalledWith({
    action: "evaluate", id: "c", version: 3, scope: "scope-b", evidence: failed.evidence, result: "fail",
  });
  fireEvent.click(button("Remove"));
  fireEvent.click(button("Cancel"));
  expect(write).toHaveBeenCalledOnce();
  write.mockResolvedValueOnce({ ...initial, version: 5, scope: stale.scope });
  fireEvent.click(button("Remove"));
  fireEvent.click(button("Remove"));
  await waitFor(() => expect(toggle).toHaveTextContent("Checks & research"));
  expect(write).toHaveBeenLastCalledWith({ action: "remove", version: 4, scope: "scope-b", id: "c" });
});

it("preserves the operator's draft after a rejected write and retries against the refreshed version only on request", async () => {
  const { write, read } = await mount();
  write.mockRejectedValueOnce(new Error("Revision conflict"));
  read.mockResolvedValueOnce({ ...initial, version: 8, scope: "new" });
  fill("Acceptance criterion", openCheck.text);
  fireEvent.click(button("Add"));
  expect(await screen.findByRole("alert")).toHaveTextContent("Revision conflict");
  await waitFor(() => expect(read).toHaveBeenCalledTimes(2));
  expect(field("Acceptance criterion")).toHaveValue(openCheck.text);
  expect(write).toHaveBeenCalledOnce();
  write.mockResolvedValueOnce({ ...initial, scope: "new", version: 9, ready: false, criteria: [openCheck] });
  fireEvent.click(button("Add"));
  await waitFor(() => expect(field("Acceptance criterion")).toHaveValue(""));
  expect(write).toHaveBeenLastCalledWith({ action: "add", text: openCheck.text, scope: "new", version: 8 });
  expect(screen.queryByRole("alert")).toBeNull();
});

it("hides stale success after a failed reload and restores the unsent draft when refresh recovers", async () => {
  const view = { ...initial, criteria: [passed] };
  const { write, read, toggle } = await mount(view);
  expect(toggle).toHaveTextContent("Criteria met");
  fill("Acceptance criterion", "Another condition");
  write.mockRejectedValueOnce(new Error("Save failed"));
  read.mockRejectedValue(new Error("Offline"));
  fireEvent.click(button("Add"));
  await waitFor(() => expect(toggle).toHaveTextContent("Unavailable"));
  expect(screen.getByRole("alert")).toBeVisible();
  expect(screen.queryByRole("button", { name: /Export a blank file.*Passed/ })).toBeNull();
  expect(screen.queryByRole("button", { name: "Add" })).toBeNull();
  read.mockResolvedValue(view);
  fireEvent.click(button("Refresh"));
  await waitFor(() => expect(toggle).toHaveTextContent("Criteria met"));
  expect(field("Acceptance criterion")).toHaveValue("Another condition");
  expect(write).toHaveBeenCalledOnce();
});

it("keeps a newer cache entry when a superseded mutation resolves and invalidates only this workspace's other views", async () => {
  const { client, write, toggle } = await mount();
  const sameIssueOtherLocale = [...studioKey.slice(0, 3), "uk"];
  const otherIssue = ["issue-studio", issue.wsId, "other", "en"];
  const otherWorkspace = ["issue-studio", "foreign", issue.issueId, "en"];
  for (const key of [sameIssueOtherLocale, otherIssue, otherWorkspace]) client.setQueryData(key, initial);
  const gate = deferred();
  write.mockReturnValueOnce(gate.promise);
  fill("Acceptance criterion", openCheck.text);
  fireEvent.click(button("Add"));
  await waitFor(() => expect(write).toHaveBeenCalledOnce());
  act(() => { client.setQueryData(studioKey, { ...initial, version: 5, ready: false, criteria: [openCheck] }); });
  gate.resolve({ ...initial, version: 4, criteria: [passed] });
  await waitFor(() => expect(button("Refresh")).toBeEnabled());
  expect(client.getQueryData<Studio>(studioKey)?.version).toBe(5);
  expect(toggle).toHaveTextContent("1 to verify");
  expect(client.getQueryState(sameIssueOtherLocale)?.isInvalidated).toBe(true);
  expect(client.getQueryState(otherIssue)?.isInvalidated).toBe(true);
  expect(client.getQueryState(otherWorkspace)?.isInvalidated).toBe(false);
});

it("shows failed CI details independently of criteria, then prioritizes a pipeline request for human review", async () => {
  const { toggle, read } = await mount({
    ...initial, criteria: [passed], ci: { status: "failed", pulls: [{
      repo: "team/site", number: 12, head: "123456789abcdef", status: "failed",
      checks: [{ name: "Browser test", status: "failed" }],
    }] },
  });
  expect(toggle).toHaveTextContent("Review needed");
  expect(screen.getByText("1 / 1")).toBeVisible();
  fireEvent.click(screen.getByText(/team\/site #12/));
  expect(screen.getByText("12345678")).toBeVisible();
  expect(screen.getByText("Browser test")).toBeVisible();
  read.mockResolvedValueOnce({ ...initial, criteria: [passed], pipeline, ci: {
    status: "stale", pulls: [{ repo: "team/site", number: 12, head: "abcd1234", status: "stale", checks: [] }],
  } });
  fireEvent.click(button("Refresh"));
  expect(await screen.findByText("Awaiting current results")).toBeVisible();
  expect(toggle).toHaveTextContent("Review needed");
  expect(screen.queryByText("Browser test")).toBeNull();
});

it("keeps lessons unavailable until the issue belongs to a project", async () => {
  const { write } = await mount(initial, "en", null);
  tab("Lessons");
  expect(screen.getByText(/Add this issue to a project/)).toBeVisible();
  expect(screen.queryByRole("button", { name: "Propose lesson" })).toBeNull();
  expect(write).not.toHaveBeenCalled();
});

it("proposes and approves a lesson, then imports a different approved rule as an open criterion only once", async () => {
  const source = {
    id: "original", text: "Check encoding", evidence: "Corrupt characters", approved: true,
    project_id: "project", issue_id: "another", title: "Importer", number: 17,
  } as const;
  const view = { ...initial, library: [source] };
  const { write, toggle } = await mount(view);
  tab("Lessons");
  const lesson = { id: "new", project_id: "project", text: "Check headers", evidence: "Missing labels", approved: false };
  fill("Reusable lesson", lesson.text);
  expect(button("Propose lesson")).toBeDisabled();
  fill("Supporting evidence", " " + lesson.evidence + " ");
  write.mockResolvedValueOnce({ ...view, version: 4, lessons: [lesson] });
  fireEvent.click(button("Propose lesson"));
  const approval = await screen.findByRole("button", { name: "Approve" });
  expect(write).toHaveBeenCalledWith({
    action: "propose", version: 3, scope: "scope-a", text: lesson.text, evidence: lesson.evidence,
  });
  expect(field("Reusable lesson")).toHaveValue("");
  expect(field("Supporting evidence")).toHaveValue("");
  const approved = { ...view, version: 5, lessons: [{ ...lesson, approved: true }] };
  write.mockResolvedValueOnce(approved);
  fireEvent.click(approval);
  expect(await screen.findByText("Approved")).toBeVisible();
  expect(write).toHaveBeenLastCalledWith({ action: "approve", id: lesson.id, version: 4, scope: "scope-a" });
  expect(screen.getByText("#17 · Importer")).toBeVisible();
  expect(write).toHaveBeenCalledTimes(2);
  write.mockResolvedValueOnce({
    ...approved, version: 6, ready: false, criteria: [{ ...openCheck, text: source.text.toUpperCase() }],
  });
  fireEvent.click(button("Use as criterion"));
  expect(await screen.findByRole("button", { name: "Added" })).toBeDisabled();
  expect(write).toHaveBeenLastCalledWith({ action: "add", text: source.text, version: 5, scope: "scope-a" });
  expect(toggle).toHaveTextContent("1 to verify");
});

it("delegates only the server prompt and resets research only on explicit confirmation", async () => {
  const view = { ...initial, criteria: [passed] };
  const { write, onDelegate } = await mount(view);
  tab("Research");
  const active: Studio = {
    ...view, version: 4, prompt: "Isolated task",
    research: { mode: "quick", brief: issue.title, round: "A", revision: 0, entries: [], status: "collect" },
  };
  write.mockResolvedValueOnce(active);
  fireEvent.click(button("Start research"));
  fireEvent.click(await screen.findByRole("button", { name: "Draft agent task" }));
  expect(write).toHaveBeenCalledWith({
    action: "start", mode: "quick", brief: issue.title, version: 3, scope: "scope-a",
  });
  expect(onDelegate).toHaveBeenCalledWith(active.prompt);
  expect(write).toHaveBeenCalledOnce();
  fireEvent.click(button("Reset"));
  const dialog = within(await screen.findByRole("alertdialog"));
  expect(write).toHaveBeenCalledOnce();
  write.mockResolvedValueOnce({ ...view, version: 5 });
  fireEvent.click(dialog.getByRole("button", { name: "Delete research" }));
  expect(await screen.findByRole("button", { name: "Start research" })).toBeVisible();
  expect(write).toHaveBeenLastCalledWith({ action: "reset", version: 4, scope: "scope-a" });
  tab("Checks");
  expect(button(/Export a blank file.*Passed/)).toBeVisible();
});

const study: NonNullable<Studio["research"]> = {
  status: "collect", round: "A", mode: "quick", brief: "Compare exports", entries: [], revision: 0,
};
const flow = {
  operator_id: "operator", contributor_ids: ["a"], reviewer_id: "b", steps: 1,
  status: "running" as const, retries: 0, can_retry: false,
};

function agentFixtures() {
  const agent = {
    workspace_id: issue.wsId, owner_id: "operator", runtime_id: "own", permission_mode: "private",
    archived_at: null, status: "idle", invocation_targets: [],
  };
  vi.mocked(api.listAgents).mockResolvedValue([
    { ...agent, id: "a", name: "Alpha" },
    { ...agent, id: "b", name: "Beta" },
    { ...agent, id: "c", name: "Shared", owner_id: "peer", runtime_id: "other", permission_mode: "public_to",
      invocation_targets: [{ target_type: "workspace" }] },
    { ...agent, id: "d", name: "Archived", archived_at: "2026-09-11" },
    { ...agent, id: "e", name: "Unbound", runtime_bound: false },
    { ...agent, id: "f", name: "Borrowed runtime", runtime_id: "other" },
    { ...agent, id: "g", name: "Private peer", owner_id: "peer" },
  ] as never);
  vi.mocked(api.listRuntimes).mockResolvedValue([
    { id: "own", workspace_id: issue.wsId, owner_id: "operator" },
    { id: "other", workspace_id: issue.wsId, owner_id: "peer" },
  ] as never);
}

async function choose(label: string, value: string, excluded: string[] = []) {
  const user = userEvent.setup();
  await user.click(await screen.findByRole("combobox", { name: label }));
  const option = await screen.findByRole("option", { name: value });
  for (const name of excluded) expect(screen.queryByRole("option", { name })).toBeNull();
  await user.click(option);
  await waitFor(() => expect(screen.getByRole("combobox", { name: label })).toHaveTextContent(value));
}

it("starts agent research only on explicit request with private distinct agents and a manual decision by default", async () => {
  const { write } = await mount({ ...initial, research: study, prompt: "Fresh assignment" });
  agentFixtures();
  tab("Research");
  expect(api.listAgents).not.toHaveBeenCalled();
  fireEvent.click(button("Choose agents"));
  expect(button("Start agent runs")).toBeDisabled();
  await choose("Contributor 1", "Alpha", ["Archived", "Borrowed runtime", "Shared", "Unbound", "Private peer"]);
  await choose("Independent reviewer", "Beta", ["Alpha"]);
  expect(write).not.toHaveBeenCalled();
  write.mockResolvedValueOnce({ ...initial, version: 4, research: { ...study, flow } });
  fireEvent.click(button("Start agent runs"));
  expect(await screen.findByRole("button", { name: "Pause" })).toBeVisible();
  expect(write).toHaveBeenCalledWith({
    action: "flow", revision: 0, version: 3, scope: "scope-a",
    request: { action: "start", contributor_ids: ["a"], reviewer_id: "b" },
  });
  expect(screen.queryByRole("button", { name: "Save finding" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Reset" })).toBeNull();
}, 15000);

it("pauses and resumes against the correct revision, confirms cancellation and reopens manual submissions", async () => {
  const running: Studio = { ...initial, research: { ...study, flow } };
  const { write } = await mount(running);
  tab("Research");
  write.mockResolvedValueOnce({ ...running, version: 4, research: { ...study, flow: { ...flow, status: "paused" } } });
  fireEvent.click(button("Pause"));
  const resume = await screen.findByRole("button", { name: "Resume" });
  expect(write).toHaveBeenLastCalledWith({
    action: "flow", request: { action: "pause" }, revision: 0, scope: "scope-a", version: 3,
  });
  write.mockResolvedValueOnce({ ...running, version: 5 });
  fireEvent.click(resume);
  await screen.findByRole("button", { name: "Pause" });
  expect(write).toHaveBeenLastCalledWith(expect.objectContaining({ request: { action: "resume" }, version: 4 }));
  fireEvent.click(button("Stop agent runs"));
  expect(write).toHaveBeenCalledTimes(2);
  write.mockResolvedValueOnce({ ...running, version: 6, research: { ...study, flow: { ...flow, status: "cancelled" } } });
  fireEvent.click(button("Continue manually"));
  expect(await screen.findByRole("button", { name: "Save finding" })).toBeVisible();
  expect(write).toHaveBeenLastCalledWith(expect.objectContaining({ request: { action: "cancel" }, version: 5 }));
});

it("does not grant operator controls to a viewer or send a decision on their behalf", async () => {
  const { write } = await mount({ ...initial, research: {
    ...study, status: "decide", revision: 4, round: "", flow: { ...flow, status: "waiting_decision", operator_id: "someone-else" },
  } });
  tab("Research");
  expect(screen.getByText(/Only the person/)).toBeVisible();
  expect(screen.queryByRole("button", { name: "Save decision" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Stop agent runs" })).toBeNull();
  expect(write).not.toHaveBeenCalled();
});

it("allows only a confirmed cancellation request for administrators recovering someone else's run", async () => {
  const other = { ...flow, operator_id: "former-member" };
  const { write } = await mount({ ...initial, research: { ...study, flow: other } });
  vi.mocked(api.listMembers).mockResolvedValue([{ user_id: "operator", role: "admin" }] as never);
  tab("Research");
  expect(await screen.findByText(/operator has lost access/)).toBeVisible();
  expect(screen.queryByRole("button", { name: "Pause" })).toBeNull();
  fireEvent.click(button("Stop agent runs"));
  expect(write).not.toHaveBeenCalled();
  write.mockResolvedValueOnce({ ...initial, version: 4, research: { ...study, flow: { ...other, status: "cancelled" } } });
  fireEvent.click(button("Continue manually"));
  expect(await screen.findByRole("button", { name: "Save finding" })).toBeVisible();
  expect(write).toHaveBeenCalledWith({
    action: "flow", request: { action: "cancel" }, revision: 0, version: 3, scope: "scope-a",
  });
});

it("offers only approved retries while preserving the choice to finish manually", async () => {
  const failed = { ...flow, status: "failed" as const, can_retry: true, error: "No evidence", retries: 1 };
  const { write } = await mount({ ...initial, research: { ...study, flow: failed } });
  tab("Research");
  expect(screen.getByText("No evidence")).toBeVisible();
  write.mockResolvedValueOnce({
    ...initial, version: 4, research: { ...study, flow: { ...failed, retries: 2, can_retry: false } },
  });
  fireEvent.click(button("Retry"));
  await waitFor(() => expect(screen.queryByRole("button", { name: "Retry" })).toBeNull());
  expect(button("Stop agent runs")).toBeEnabled();
  expect(write).toHaveBeenLastCalledWith({
    action: "flow", request: { action: "retry" }, version: 3, scope: "scope-a", revision: 0,
  });
});

it("returns the decision to the operator without authorizing any automatic decision", async () => {
  const entry = {
    author: "Agent", kind: "synthesize", text: "CSV", evidence: "First test", round: "A", verdict: "", choice: "",
  };
  const { write } = await mount({
    ...initial, research: {
      ...study, status: "decide", revision: 4, round: "", flow: { ...flow, status: "waiting_decision" },
      entries: [entry, { ...entry, round: "B", text: "JSON", evidence: "-A Different format" }],
    },
  });
  tab("Research");
  expect(button("Save decision")).toBeDisabled();
  expect(screen.queryByRole("button", { name: "Reset" })).toBeNull();
  expect(write).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("radio", { name: /JSON/ }));
  fill("Decision by", "Lee");
  fill("Proposed outcome", "Use JSON");
  fill("Rationale and evidence", "Required by the importer");
  const decision = { author: "Lee", kind: "decide", text: "Use JSON", evidence: "Required by the importer",
    round: "", verdict: "", choice: "B" };
  write.mockResolvedValueOnce({
    ...initial, version: 4, research: {
      ...study, status: "verify", revision: 5, round: "", flow: { ...flow, status: "waiting_decision" },
      entries: [entry, decision],
    },
  });
  fireEvent.click(button("Save decision"));
  expect(await screen.findByText("Preparing review")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Save review" })).toBeNull();
  expect(write).toHaveBeenCalledTimes(1);
  expect(write).toHaveBeenCalledWith({ action: "submit", version: 3, scope: "scope-a", entry: decision });
});

it("reserves retry for the pipeline operator while another member can still request cancellation", async () => {
  const { write } = await mount({ ...initial, pipeline: { ...pipeline, operator_id: "peer" } });
  tab("Pipeline");
  expect(button("Stop pipeline")).toBeEnabled();
  expect(screen.queryByRole("button", { name: "Retry pipeline" })).toBeNull();
  expect(write).not.toHaveBeenCalled();
});

it("requires confirmation for an optional pipeline and accepts a workspace agent without changing workflow assignments", async () => {
  const { write } = await mount();
  agentFixtures();
  tab("Pipeline");
  await choose("Executor", "Alpha", ["Unbound", "Archived", "Private peer"]);
  await choose("Reviewer", "Beta", ["Alpha"]);
  await choose("Fixer", "Shared", ["Alpha", "Beta"]);
  fireEvent.click(button("Start pipeline"));
  const dialog = within(await screen.findByRole("alertdialog"));
  expect(write).not.toHaveBeenCalled();
  write.mockResolvedValueOnce({ ...initial, version: 4, pipeline });
  fireEvent.click(dialog.getByRole("button", { name: "Confirm and run" }));
  expect(await screen.findByRole("button", { name: "Retry pipeline" })).toBeVisible();
  expect(write).toHaveBeenCalledWith({
    action: "pipeline_start", version: 3, scope: "scope-a", executor_id: "a", reviewer_id: "b", fixer_id: "c",
  });
  expect(screen.getByText(pipeline.reason)).toBeVisible();
  write.mockResolvedValueOnce({ ...initial, version: 5, pipeline: { ...pipeline, stage: "ci" } });
  fireEvent.click(button("Retry pipeline"));
  expect(await screen.findByText("Waiting for CI")).toBeVisible();
  expect(write).toHaveBeenLastCalledWith({ action: "pipeline_retry", version: 4, scope: "scope-a" });
  fireEvent.click(button("Stop pipeline"));
  expect(write).toHaveBeenCalledTimes(2);
  write.mockResolvedValueOnce({ ...initial, version: 6, pipeline: { ...pipeline, stage: "cancelled" } });
  fireEvent.click(await screen.findByRole("button", { name: "Stop future steps" }));
  expect(await screen.findByText("Cancelled")).toBeVisible();
  expect(write).toHaveBeenLastCalledWith({ action: "pipeline_cancel", version: 5, scope: "scope-a" });
}, 15000);
