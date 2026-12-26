import { z } from "zod";
import { api, parseWithFallback } from "../api";

const day = z.string().regex(/^\d{4}-\d{2}-\d{2}$/).refine((value) => {
  const d = new Date(value);
  return Number.isFinite(d.getTime()) && d.toISOString().slice(0, 10) === value;
});
const count = z.number().int().nonnegative();
const key = z.string().min(1);
const schema = z.object({
  workspace: key, project: z.string(), today: day, from: day, to: day,
  timezone: key, previous: z.union([z.literal(""), day]),
  workers: z.array(z.object({ key, kind: key, name: z.string() })),
  projects: z.array(z.object({ id: key, title: z.string() })),
  issues: z.array(z.object({
    id: key, identifier: key, title: z.string(), project: z.string(), worker: key,
    status: key, category: key, created: day, completed: day.nullable(), due: day.nullable(),
    blockers: z.array(key),
  })),
  events: z.array(z.object({ issue: key, worker: key, day, count, comments: count })),
});

export type TeamData = z.infer<typeof schema>;
export type Worker = TeamData["workers"][number];
export type Issue = TeamData["issues"][number];
type Activity = TeamData["events"][number];
export type Selection = { from: string; to: string; project: string; tz: string };
export type Metric = "done" | "open" | "overdue" | "blocked" | "activity" | "age";
export type Sort = Metric | "name";

export async function fetchTeam(wsId: string, selection: Selection, signal?: AbortSignal) {
  const { from, to, project, tz } = selection;
  const params = new URLSearchParams({ from, to, tz });
  if (project) params.set("project_id", project);
  const raw = await api.request(`/api/dashboard/team?${params}`, { signal, headers: { "X-Workspace-ID": wsId } });
  const result = parseWithFallback<TeamData | null>(raw, schema, null, { endpoint: "GET /api/dashboard/team" });
  if (!result || result.workspace !== wsId || result.project !== project || result.from !== from || result.to !== to ||
    from > to || to > result.today || distance(from, to) > 365 ||
    (result.previous && distance(result.previous, from) !== distance(from, to) + 1)) {
    throw new Error("Invalid team response");
  }
  const projects = new Set(result.projects.map((p) => p.id));
  const people = new Set(result.workers.map((w) => w.key));
  const issues = new Set(result.issues.map((i) => i.id));
  if ((project && !projects.has(project)) || issues.size !== result.issues.length || people.size !== result.workers.length ||
    result.issues.some((i) => (project && i.project !== project) || (i.project && !projects.has(i.project)) ||
      (i.worker !== "other" && !people.has(i.worker))) ||
    result.events.some((e) => !issues.has(e.issue) || !people.has(e.worker) || e.day < from || e.day > to || e.comments > e.count)) {
    throw new Error("Inconsistent team response");
  }
  return result;
}

export const distance = (from: string, to: string) => (Date.parse(to) - Date.parse(from)) / 86400000;
export const open = (i: Issue) => i.category === "started" || i.category === "unstarted";
export const blocked = (i: Issue) => open(i) && (i.status === "blocked" || i.blockers.length > 0);
export const overdue = (i: Issue, today: string) => open(i) && !!i.due && i.due < today;
export const age = (i: Issue, today: string) => Math.max(0, distance(i.created, today));
export const done = (i: Issue, data: TeamData) => i.category === "done" && !!i.completed &&
  i.completed >= data.from && i.completed <= data.to;

export function median(values: number[]) {
  if (values.length === 0) return null;
  const sorted = values.slice().sort((a, b) => a - b);
  const middle = Math.floor(values.length / 2);
  return ((sorted[middle] ?? 0) + (sorted[Math.floor((values.length - 1) / 2)] ?? 0)) / 2;
}

function stats(data: TeamData, issues: Issue[], events: Activity[]) {
  const current = issues.filter(open);
  const completed = issues.filter((i) => done(i, data));
  return {
    done: completed.length,
    previous: data.previous ? issues.filter((i) => i.category === "done" && i.completed &&
      i.completed >= data.previous && i.completed < data.from).length : null,
    open: current.length,
    active: current.filter((i) => i.category === "started").length,
    age: median(current.map((i) => age(i, data.today))),
    lead: median(completed.map((i) => age(i, i.completed!))),
    overdue: current.filter((i) => overdue(i, data.today)).length,
    blocked: current.filter(blocked).length,
    days: new Set(events.map((e) => e.day)).size,
    activity: events.reduce((n, e) => n + e.count, 0),
    comments: events.reduce((n, e) => n + e.comments, 0),
    last: events.reduce((day, e) => day > e.day ? day : e.day, ""),
  };
}

function group<T extends {worker: string}>(items: T[]) {
  const map = new Map<string, T[]>();
  for (const item of items) {
    const list = map.get(item.worker);
    if (list) list.push(item);
    else map.set(item.worker, [item]);
  }
  return map;
}

export type Row = Worker & ReturnType<typeof stats>;
export function summarize(data: TeamData, worker: string, otherLabel: string) {
  const people = [...data.workers];
  const assigned = group(data.issues);
  const authors = group(data.events);
  if (assigned.has("other")) people.push({ key: "other", name: otherLabel, kind: "other" });
  const selected = people.filter((p) => !worker || p.key === worker);
  const issues = worker ? assigned.get(worker) ?? [] : data.issues;
  const events = worker ? authors.get(worker) ?? [] : data.events;
  const rows = selected.map((p) => ({ ...p, ...stats(data, assigned.get(p.key) ?? [], authors.get(p.key) ?? []) }));
  const totals = stats(data, issues, events);
  const days = distance(data.from, data.to) + 1;
  const daily = Array.from({ length: days }, (_, n) => ({
    day: new Date(Date.parse(data.from) + n * 86400000).toISOString().slice(0, 10),
    done: 0, previous: 0, activity: 0,
  }));
  for (const issue of issues) {
    if (!issue.completed || issue.category !== "done") continue;
    const prev = issue.completed < data.from;
    if (prev && !data.previous) continue;
    const item = daily[distance(prev ? data.previous : data.from, issue.completed)];
    if (item) item[prev ? "previous" : "done"]++;
  }
  for (const event of events) {
    const item = daily[distance(data.from, event.day)];
    if (item) item.activity += event.count;
  }
  // An actor may have commented on someone else's issue. Keep that evidence
  // separate so it can never inflate their own completion or workload totals.
  const activityIds = new Set(events.map((e) => e.issue));
  const activityIssues = data.issues.filter((i) => activityIds.has(i.id));
  return { rows, totals, people, daily, issues, events, activityIssues };
}
export type Summary = ReturnType<typeof summarize>;

export function compareRows(rows: Row[], search: string, sort: Sort, descending: boolean, locale: string) {
  const needle = search.toLocaleLowerCase(locale).trim();
  return rows.filter((r) => r.name.toLocaleLowerCase(locale).includes(needle)).sort((a, b) => {
    const name = a.name.localeCompare(b.name, locale);
    if (sort === "name") return descending ? -name : name;
    const left = a[sort], right = b[sort];
    if (left === null || right === null) return left === right ? name : left === null ? 1 : -1;
    return (descending ? right - left : left - right) || name;
  });
}

// Disarm spreadsheet formulas even after leading whitespace and embedded
// delimiters. Keep the BOM for native spreadsheet UTF-8 detection.
export function csv(rows: Array<Array<string | number | null>>) {
  return "\ufeff" + rows.map((row) => row.map((field) => {
    const value = String(field ?? "").replace(/\p{Cc}/gu, " ");
    const safe = /^[\s\p{Cf}]*[=+@-]/u.test(value) ? "'" + value : value;
    return '"' + safe.replaceAll('"', '""') + '"';
  }).join(",")).join("\r\n") + "\r\n";
}
