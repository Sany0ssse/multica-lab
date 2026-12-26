import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { ResearchRoster } from "./research-roster";

afterEach(cleanup);

const button = (name: string) => screen.getByRole("button", { name });

function renderPlan(count: number, uk = false) {
  const run = vi.fn().mockResolvedValue(true);
  const cancel = vi.fn();
  const options = Array.from({ length: count }, (_, n) => ({
    id: "id-" + n, label: "Investigator " + n, offline: n === 0,
  }));
  render(<ResearchRoster options={options} count={18} uk={uk} loading={false} error={false}
    busy={false} run={run} cancel={cancel} />);
  return { run, cancel };
}

it("fills six independent teams without running and requires a review after role changes", { timeout: 20_000 }, async () => {
  const { run } = renderPlan(23);
  const user = userEvent.setup();
  const fill = await screen.findByRole("button", { name: "Fill required roles" });
  const start = button("Start agent runs");
  expect(start).toBeDisabled();
  fireEvent.click(fill);
  expect(run).not.toHaveBeenCalled();
  expect(screen.getByRole("combobox", { name: "A1" })).toHaveTextContent("Investigator 1");
  expect(screen.getByRole("combobox", { name: "F3" })).toHaveTextContent("Investigator 18");
  expect(screen.getByRole("combobox", { name: "Synthesis lead" })).toHaveTextContent("Investigator 19");
  expect(start).toBeDisabled();
  const confirm = screen.getByRole("checkbox");
  fireEvent.click(confirm);
  expect(start).toBeEnabled();
  await user.click(screen.getByRole("combobox", { name: "Decision" }));
  expect(screen.queryByRole("option", { name: "Investigator 1" })).toBeNull();
  expect(screen.queryByRole("option", { name: "Investigator 19" })).toBeNull();
  await user.click(await screen.findByRole("option", { name: "Investigator 21" }));
  expect(confirm).not.toBeChecked();
  expect(start).toBeDisabled();
  fireEvent.click(confirm);
  fireEvent.click(start);
  expect(run).toHaveBeenCalledExactlyOnceWith({
    action: "start", contributor_ids: Array.from({ length: 18 }, (_, n) => "id-" + (n + 1)),
    synthesis_agent_id: "id-19", reviewer_id: "id-20", decision_agent_id: "id-21",
  });
});

it("shows the shortfall and a manual route in Ukrainian", async () => {
  const { run, cancel } = renderPlan(19, true);
  expect(await screen.findByText(/Доступно 19 з 20/)).toBeVisible();
  expect(button("Запустити агентів")).toBeDisabled();
  fireEvent.click(button("Повернутися до ручного режиму"));
  expect(cancel).toHaveBeenCalledOnce();
  expect(run).not.toHaveBeenCalled();
});
