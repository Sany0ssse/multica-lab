import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { ResearchEntry, ResearchState } from "@multica/core/issue-pipeline";
import { ResearchStudio } from "./research-studio";

afterEach(cleanup);

// Server tests cover the state machine. These exercise the operator's handoffs.
function props(state: ResearchState | null = null) {
  return {
    state, title: "Compare two layouts", prompt: "Independent assignment", uk: false, busy: false,
    onStart: vi.fn().mockResolvedValue(true),
    onSubmit: vi.fn().mockResolvedValue(true),
    onReset: vi.fn().mockResolvedValue(true),
    onDelegate: vi.fn(),
  };
}

const contribution: ResearchEntry = {
  kind: "collect", round: "A", author: "Morgan", text: "Earlier result",
  evidence: "First test", choice: "", verdict: "",
};
const study: ResearchState = {
  mode: "full", status: "collect", brief: "Layout", round: "A", revision: 1, entries: [contribution],
};
const synthesis = { ...contribution, kind: "synthesize", text: "Grid" };
const other = { ...synthesis, round: "B", text: "List", evidence: "-A Narrow screens" };
const decision = { ...contribution, kind: "decide", round: "", text: "Grid on desktop", choice: "A" };
const review = { ...decision, kind: "verify", author: "Jo", choice: "", verdict: "accept" };

function fill(name: string, value: string) {
  fireEvent.change(screen.getByRole("textbox", { name }), { target: { value } });
}

it("starts the chosen route with an editable brief and supports keyboard submission", async () => {
  const p = props();
  render(<ResearchStudio {...p} />);
  expect(screen.getByRole("textbox", { name: "Research question" })).toHaveValue(p.title);
  fireEvent.click(screen.getByRole("radio", { name: /Full/ }));
  fill("Research question", "  Which layout works?  ");
  fireEvent.keyDown(screen.getByRole("textbox"), { key: "Enter", ctrlKey: true });
  expect(p.onStart).toHaveBeenCalledWith("full", "Which layout works?");
});

it("copies or delegates only the supplied prompt and keeps failed submissions editable", async () => {
  const user = userEvent.setup();
  const p = props(study);
  p.onSubmit.mockResolvedValueOnce(false);
  render(<ResearchStudio {...p} />);
  await user.click(screen.getByRole("button", { name: "Copy prompt" }));
  expect(await navigator.clipboard.readText()).toBe(p.prompt);
  await user.click(screen.getByRole("button", { name: "Draft agent task" }));
  expect(p.onDelegate).toHaveBeenCalledWith(p.prompt);
  expect(p.onSubmit).not.toHaveBeenCalled();
  fill("Contributor", " Casey ");
  fill("Finding", "Compact controls");
  fill("Evidence", "Keyboard test");
  const save = screen.getByRole("button", { name: "Save finding" });
  await user.click(save);
  expect(await screen.findByRole("alert")).toBeVisible();
  expect(screen.getByRole("textbox", { name: "Finding" })).toHaveValue("Compact controls");
  await user.click(save);
  expect(p.onSubmit).toHaveBeenCalledTimes(2);
  expect(p.onSubmit).toHaveBeenCalledWith({
    ...contribution, author: "Casey", text: "Compact controls", evidence: "Keyboard test",
  });
});

it("keeps the quick synthesis with a contributor and checks earlier evidence", async () => {
  const p = props({ ...study, mode:"quick", round: "B", status: "synthesize", entries: [
    contribution, synthesis, { ...contribution, round: "B", author: "Ali" },
  ] });
  render(<ResearchStudio {...p} />);
  expect(screen.getByRole("combobox", { name: "Contributor" })).toHaveValue("Ali");
  fill("Approach", "List");
  fill("Evidence", "Narrow screens");
  const save = screen.getByRole("button", { name: "Save approach" });
  expect(save).toBeDisabled();
  fill("Evidence", "-A Narrow screens");
  fireEvent.click(save);
  expect(p.onSubmit).toHaveBeenCalledWith({ ...other, author: "Ali" });
});

it("reserves full-mode investigators across rounds, summaries and decisions", () => {
  const separate = { ...synthesis, author: "Lead" };
  const p = props({ ...study, round: "B", entries: [contribution, separate] });
  const view = render(<ResearchStudio {...p} />);
  fill("Contributor", " mOrGaN ");
  expect(screen.getByRole("alert")).toBeVisible();
  view.rerender(<ResearchStudio {...p} state={{ ...study, revision: 3, status: "synthesize" }} />);
  fill("Synthesis lead", contribution.author);
  expect(screen.getByRole("alert")).toBeVisible();
  fill("Synthesis lead", "Other");
  expect(screen.queryByRole("alert")).toBeNull();
  view.rerender(<ResearchStudio {...p} state={{ ...study, entries: [contribution, separate], round: "", revision: 24, status: "decide" }} />);
  fill("Decision by", separate.author);
  expect(screen.getByRole("alert")).toBeVisible();
});

it("retains old full study history without accepting more reused contributors", () => {
  const p = props({ ...study, round: "B", entries: [contribution, synthesis] });
  render(<ResearchStudio {...p} />);
  expect(screen.getByText(/earlier study reused investigators/)).toBeVisible();
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.getByRole("button", { name: "Reset" })).toBeVisible();
});

it("offers the same clean text for manual copy when clipboard access fails", async () => {
  const user = userEvent.setup();
  const p = props(study);
  const copy = vi.spyOn(navigator.clipboard, "writeText").mockRejectedValueOnce(new Error("denied"));
  try {
    render(<ResearchStudio {...p} />);
    await user.click(screen.getByRole("button", { name: "Copy prompt" }));
    const preview = await screen.findByRole("textbox", { name: "Agent prompt" });
    expect(preview).toBeVisible();
    expect(preview).toHaveValue(p.prompt);
    expect(p.onSubmit).not.toHaveBeenCalled();
    expect(p.onDelegate).not.toHaveBeenCalled();
  } finally {
    copy.mockRestore();
  }
});

it("shows alternatives and attaches the choice to the decision without double submissions", async () => {
  const p = props({ ...study, mode: "quick", round: "", status: "decide", entries: [synthesis, other] });
  p.onSubmit.mockImplementation(() => new Promise(() => {}));
  render(<ResearchStudio {...p} />);
  fireEvent.click(screen.getByRole("radio", { name: /List/ }));
  fill("Decision by", "Drew");
  fill("Proposed outcome", "Use the list");
  fill("Rationale and evidence", "Mobile test");
  const save = screen.getByRole("button", { name: "Save decision" });
  fireEvent.click(save);
  fireEvent.click(save);
  expect(p.onSubmit).toHaveBeenCalledTimes(1);
  expect(p.onSubmit).toHaveBeenCalledWith({
    ...decision, author: "Drew", text: "Use the list", evidence: "Mobile test", choice: "B",
  });
});

it("requires a fresh reviewer, then reuses that identity for the audit and supports revision", () => {
  const p = props({ ...study, round: "", status: "verify", entries: [synthesis, other, decision] });
  const view = render(<ResearchStudio {...p} />);
  fill("Reviewer", " morgan ");
  fill("Review", "Checks passed");
  fill("Evidence", "Checks");
  fireEvent.click(screen.getByRole("radio", { name: "Accept" }));
  expect(screen.getByRole("button", { name: "Save review" })).toBeDisabled();
  view.rerender(<ResearchStudio {...p} state={{ ...study, round: "", revision: 2, status: "audit",
    entries: [synthesis, other, decision, review] }} />);
  const author = screen.getByRole("textbox", { name: "Reviewer" });
  expect(author).toHaveValue("Jo");
  expect(author).toHaveAttribute("readonly");
  expect(screen.getByRole("textbox", { name: "Review" })).toHaveValue("");
  fireEvent.click(screen.getByRole("radio", { name: "Request revision" }));
  fill("Review", "Check phones again");
  fill("Evidence", "Overflow at 320px");
  fireEvent.click(screen.getByRole("button", { name: "Save audit" }));
  expect(p.onSubmit).toHaveBeenCalledWith({
    ...review, kind: "audit", verdict: "revise", text: "Check phones again", evidence: "Overflow at 320px",
  });
});

it("shows a localized terminal result and asks before discarding the history", async () => {
  const p = props({ ...study, status: "approved", round: "", entries: [decision, review] });
  render(<ResearchStudio {...p} uk />);
  const result = screen.getByRole("region", { name: "Рішення схвалено" });
  expect(within(result).getByText("Grid on desktop")).toBeVisible();
  expect(screen.queryByRole("textbox")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Скинути" }));
  expect(p.onReset).not.toHaveBeenCalled();
  fireEvent.click(await screen.findByRole("button", { name: "Видалити дослідження" }));
  await waitFor(() => expect(p.onReset).toHaveBeenCalledOnce());
});

it("keeps the previous proposal editable and highlights why it needs revision", () => {
  const correction = { ...review, verdict: "revise", text: "Check compact sizes" };
  const p = props({ ...study, mode: "quick", status: "decide", round: "", entries: [synthesis, other, decision, correction] });
  render(<ResearchStudio {...p} />);
  expect(screen.getByRole("textbox", { name: "Proposed outcome" })).toHaveValue(decision.text);
  expect(screen.getByRole("radio", { name: /Grid/ })).toBeChecked();
  const submit = screen.getByRole("button", { name: "Save decision" });
  expect(submit).toBeDisabled();
  fill("Proposed outcome", "Grid on desktop and a list on mobile");
  fireEvent.click(submit);
  expect(p.onSubmit).toHaveBeenCalledWith({ ...decision, text: "Grid on desktop and a list on mobile" });
});

it("keeps unresolved research read-only and shows the remaining objection", () => {
  const objection = { ...review, verdict: "revise", text: "Missing compact screen results" };
  const p = props({ ...study, status: "unresolved", round: "", entries: [decision, objection] });
  render(<ResearchStudio {...p} />);
  const result = screen.getByRole("region", { name: "Needs a human decision" });
  expect(within(result).getByText(objection.text)).toBeVisible();
  expect(screen.queryByRole("button", { name: "Draft agent task" })).toBeNull();
  expect(screen.queryByRole("textbox")).toBeNull();
});
