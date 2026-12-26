import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { StudioSchema, type Studio } from "@multica/core/issue-pipeline";
import { InterfaceResults } from "./interface-results";

afterEach(cleanup);
const base: Studio = {
  scope: "a", version: 1, prompt: "", research: null, criteria: [], ready: true,
  lessons: [], library: [], ci: { status: "unlinked", pulls: [] }, interface_available: true,
};
const measurement = {
  width: 1366, height: 820, frames: 36, changes: 8, duration: 320, errors: 0,
  actions: 1, assertions: 2, overflow: 0, violations: 0, tolerance: 0,
  motion: "passed", reduced: "passed", images: Array(3).fill("/9j/AAAA"),
} as const;
const checks = {
  status: "passed", run_id: "run", updated: "2026-03-24T11:30:12Z", scope: "a",
  probes: [measurement, { ...measurement, width: 390, height: 844 }],
} satisfies Studio["interface"];
const props = { busy: false, send: vi.fn(async () => true), t: (en: string) => en };

it("keeps the completion flag aligned with evidence and rejects incomplete reports", () => {
  expect(StudioSchema.safeParse({ ...base, interface: checks }).success).toBe(true);
  for (const change of [{ probes: [] }, { scope: "old" }, { status: "failed" },
    { probes: [measurement, measurement] }, { probes: [measurement, { ...checks.probes[1], frames: 1 }] }]) {
    expect(StudioSchema.safeParse({ ...base, interface: { ...checks, ...change } }).success).toBe(false);
  }
  expect(StudioSchema.safeParse({ ...base, ready: false, interface: { ...checks, scope: "old" } }).success).toBe(true);
});

it("requires a human action, displays six thumbnails and confirms removal", () => {
  const view = render(<InterfaceResults {...props} data={base} />);
  expect(props.send).not.toHaveBeenCalled();
  fireEvent.click(screen.getByText("Require & run checks"));
  expect(props.send).toHaveBeenCalledWith({ action: "interface_run" });
  view.rerender(<InterfaceResults {...props} data={{ ...base, interface: checks }} />);
  expect(screen.getAllByRole("img")).toHaveLength(6);
  expect(screen.getByText("Mobile")).toBeTruthy();
  view.rerender(<InterfaceResults {...props} data={{ ...base, scope: "b", ready: false, interface: checks }} />);
  expect(screen.getByText("Outdated")).toBeTruthy();
  fireEvent.click(screen.getByText("Remove requirement"));
  expect(props.send).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByText("Remove checks and evidence"));
  expect(props.send).toHaveBeenCalledWith({ action: "interface_disable" });
});
