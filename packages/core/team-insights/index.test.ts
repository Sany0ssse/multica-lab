import { afterEach, expect, it, vi } from "vitest";
import { api, setApiInstance, ApiClient } from "../api";
import { age, compareRows, csv, fetchTeam, median, summarize, type Issue, type TeamData } from "./index";

const first: Issue = {
  id: "1", status: "done", category: "done", title: "Check import", identifier: "T-1",
  created: "2026-03-26", due: null, worker: "member:1", completed: "2026-03-30", project: "p", blockers: [],
};
const selection = { from: "2026-03-29", to: "2026-03-30", tz: "Europe/Kyiv", project: "p" };
const fixture: TeamData = {
  from: selection.from, to: selection.to, project: selection.project, timezone: selection.tz,
  previous:"2026-03-27", today:"2026-04-02", workspace:"w", projects:[{id:"p",title:"Data"}],
  workers:[{key:"member:1",kind:"member",name:"Operator"},{key:"agent:1",kind:"agent",name:"Scanner"}],
  issues:[
    first,
    {...first,id:"2",identifier:"T-2",completed:"2026-03-27",worker:"agent:1"},
    {...first,id:"3",identifier:"T-3",status:"in_progress",category:"started",due:"2026-04-01",completed:null,blockers:["T-4"]},
    {...first,id:"4",identifier:"T-4",status:"todo",category:"unstarted",due:"2026-04-02",completed:null,worker:"other",created:"2026-04-01"},
    {...first,id:"5",identifier:"T-5",status:"cancelled",category:"closed",completed:null,worker:"other"},
  ],
  events:[
    {issue:"1",worker:"agent:1",day:"2026-03-29",count:3,comments:1},
    {issue:"4",worker:"member:1",day:"2026-03-30",count:2,comments:2},
  ],
};

it("separates completions from a current snapshot and counts overlapping risks once per issue", () => {
  const view = summarize(fixture, "", "Other");
  expect(view.totals).toMatchObject({
    done:1, previous:1, open:2, active:1, overdue:1, blocked:1, age:4, lead:4,
    activity:5, comments:3, days:2, last:"2026-03-30",
  });
  expect(view.daily).toEqual([
    { day:"2026-03-29",done:0,previous:1,activity:3 },
    { day:"2026-03-30",done:1,previous:0,activity:2 },
  ]);
  expect(view.rows.map((r) => [r.name,r.done,r.activity,r.open])).toEqual([
    ["Operator",1,2,1],["Scanner",0,3,0],["Other",0,0,1],
  ]);
  expect(age(first, "2026-03-30")).toBe(4);
  expect(median([3,5,9])).toBe(5);
  expect(median([])).toBeNull();
});

it("attributes activity by author without taking credit for another assignee's issue", () => {
  const view = summarize({ ...fixture,previous:"" }, "agent:1","Other");
  expect(view.totals).toMatchObject({done:0,open:0,activity:3,age:null,previous:null});
  expect(view.activityIssues).toEqual([first]);
  expect(view.issues.map((i) => i.id)).toEqual(["2"]);
  expect(view.daily.every((d) => !d.done && !d.previous)).toBe(true);
});

it("searches and sorts the comparison independently of the totals, keeping empty age values last", () => {
  const view = summarize(fixture, "", "Other");
  expect(compareRows(view.rows," scAn ","activity",true,"en").map((r) => r.key)).toEqual(["agent:1"]);
  expect(compareRows(view.rows,"","age",false,"en").map((r) => r.age)).toEqual([1,7,null]);
  expect(compareRows(view.rows,"","age",true,"en").map((r) => r.age)).toEqual([7,1,null]);
  expect(view.rows[0]?.key).toBe("member:1");
});

it("exports quoted UTF-8 data with control characters, formula prefixes and quotes neutralized", () => {
  expect(csv([[" =a",'+foo, "b"', "a\nb", "@name", "-sum", 2,null]])).toBe(
    "\ufeff\"' =a\",\"'+foo, \"\"b\"\"\",\"a b\",\"'@name\",\"'-sum\",\"2\",\"\"\r\n");
});

afterEach(() => vi.restoreAllMocks());

it("scopes requests to the explicit workspace and rejects malformed, mixed-scope or incomplete evidence", async () => {
  const client = new ApiClient("https://example.test");
  setApiInstance(client);
  const request = vi.spyOn(client, "request").mockResolvedValue(fixture);
  const signal = new AbortController().signal;
  await expect(fetchTeam("w",selection,signal)).resolves.toEqual(fixture);
  expect(request).toHaveBeenCalledWith(
    "/api/dashboard/team?from=2026-03-29&to=2026-03-30&tz=Europe%2FKyiv&project_id=p",
    {signal,headers:{"X-Workspace-ID":"w"}},
  );
  expect(api.request).toBeDefined();
  for (const patch of [
    {workspace:"foreign"},{project:"other"},{from:"2026-03-01"},{previous:"2026-03-26"},{projects:[]},
    {workers:[]},{issues:[]},{issues:[first,first]},{events:[{...fixture.events[0], count:-1}]},
    {events:[{...fixture.events[0],day:"2026-03-28"}]},{to:"2026-02-30"},
  ]) {
    request.mockResolvedValueOnce({...fixture,...patch});
    await expect(fetchTeam("w",selection)).rejects.toThrow();
  }
});
