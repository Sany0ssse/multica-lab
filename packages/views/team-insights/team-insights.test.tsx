import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fetchTeam, summarize, type TeamData } from "@multica/core/team-insights";
import { evidenceFor, planning } from "./report";
import { TeamInsights } from "./team-insights";

vi.mock("@multica/core/team-insights", async (orig) => ({
  ...await orig<typeof import("@multica/core/team-insights")>(), fetchTeam: vi.fn(),
}));
vi.mock("@multica/core/auth", () => ({
  useAuthStore: (select: (state: object) => unknown) => select({ user: { id: "reader" } }),
}));
vi.mock("@multica/core/paths", async (orig) => ({
  ...await orig<typeof import("@multica/core/paths")>(),
  useWorkspacePaths: () => ({issueDetail:(ref:string) => "/lab/issues/" + ref}),
}));
vi.mock("../navigation", () => ({
  AppLink: "a", useNavigation: () => ({getShareableUrl:(href:string) => "https://example.test" + href}),
}));

const task = {
  id:"1", identifier:"LAB-1", title:"Prepare batch", project:"p", worker:"member:1",
  category:"done",status:"done",created:"2026-03-21",completed:"2026-03-29",due:null,blockers:[],
};
const fixture: TeamData = {
  workspace:"ws",project:"",timezone:"UTC",from:"2026-03-29",to:"2026-03-30",previous:"2026-03-27",today:"2026-03-30",
  workers:[{key:"member:1",name:"Operator",kind:"member"},{key:"agent:2",name:"Builder",kind:"agent"}],
  issues:[task,{...task,id:"2",identifier:"LAB-2",title:"Validate batch",category:"started",status:"blocked",
    worker:"agent:2",completed:null,due:"2026-03-29",blockers:["LAB-3"]}],
  projects:[{id:"p",title:"Import"}],
  events:[{issue:"1",worker:"agent:2",day:"2026-03-29",count:2,comments:1}],
};
const client = new QueryClient({defaultOptions:{queries:{retry:false}}});
function mount(uk = false) {
  vi.mocked(fetchTeam).mockResolvedValue(fixture);
  render(<QueryClientProvider client={client}><TeamInsights wsId="ws" timezone="UTC" maxDays={null} uk={uk} /></QueryClientProvider>);
}
afterEach(() => {
  cleanup(); client.clear(); vi.restoreAllMocks(); vi.resetAllMocks(); vi.unstubAllGlobals();
});

it("resolves daily buckets and actor evidence without treating an authored comment as a completion", () => {
  const view = summarize(fixture, "agent:2", "Other");
  const detail = {worker:"agent:2",range:"2026-03-29/2026-03-29"};
  expect(evidenceFor(fixture,view,{...detail,metric:"done"}).issues).toEqual([]);
  expect(evidenceFor(fixture,view,{...detail,metric:"activity"}).issues).toEqual([task]);
  expect(evidenceFor(fixture,view,{...detail,metric:"age",range:"8–14"}).issues.map((i) => i.identifier)).toEqual(["LAB-2"]);
  expect(planning(fixture,view,(en) => en).map((r) => r.text)).toEqual([
    "Resolve dependencies · LAB-3", "Revisit the earliest missed deadline · 2026-03-29",
  ]);
});

it("opens linked evidence for a blocked issue and its visible blocker", async () => {
  mount();
  fireEvent.click(await screen.findByRole("button",{name:"Builder · Blocked · 1"}));
  const dialog = within(await screen.findByRole("dialog"));
  expect(dialog.getByRole("link",{name:/Validate batch/})).toHaveAttribute("href","/lab/issues/LAB-2");
  expect(dialog.getByRole("link",{name:"LAB-3"})).toHaveAttribute("href","/lab/issues/LAB-3");
  expect(dialog.queryByText("Prepare batch")).toBeNull();
  fireEvent.change(dialog.getByRole("searchbox"),{target:{value:"nothing"}});
  expect(dialog.getByText("No matching issues.")).toBeVisible();
});

it("creates and downloads a reviewed personal report only on request", async () => {
  mount(true);
  const links: string[] = [];
  const create = vi.fn(() => "blob:report");
  vi.stubGlobal("URL", Object.assign(class extends URL {},{createObjectURL:create,revokeObjectURL:vi.fn()}));
  vi.spyOn(HTMLAnchorElement.prototype,"click").mockImplementation(function(this: HTMLAnchorElement) {
    links.push(this.download);
  });
  fireEvent.click(await screen.findByRole("button",{name:"Звіт виконавця · Builder"}));
  expect(screen.getByRole("heading",{name:"Builder"})).toBeVisible();
  fireEvent.click(screen.getByRole("button",{name:"Створити звіт"}));
  const dialog = within(await screen.findByRole("dialog"));
  expect(dialog.getByText("Особистий звіт")).toBeVisible();
  expect(dialog.getByText(/Усуньте залежності/)).toBeVisible();
  expect(create).not.toHaveBeenCalled();
  fireEvent.click(dialog.getByRole("checkbox",{name:"Переглянуто локально"}));
  fireEvent.click(dialog.getByRole("button",{name:"Експорт звіту"}));
  fireEvent.click(dialog.getByRole("button",{name:"CSV"}));
  expect(links).toEqual(["team-2026-03-29-2026-03-30-individual.md","team-2026-03-29-2026-03-30-individual.csv"]);
});

it("keeps the previous data off the page when a refresh loses access", async () => {
  mount();
  await screen.findByRole("heading",{name:"Team overview"});
  vi.mocked(fetchTeam).mockRejectedValueOnce(new Error("access changed"));
  fireEvent.click(screen.getByRole("button",{name:"Refresh team data"}));
  await waitFor(() => expect(screen.getByRole("alert")).toBeVisible());
  expect(screen.queryByText("Builder")).toBeNull();
  expect(screen.queryByRole("button",{name:"Create report"})).toBeNull();
});
