// Modified by Multica community fork contributors.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { setApiInstance, type ApiClient } from "@multica/core/api";
import { renderWithI18n } from "../../test/i18n";
import userEvent from "@testing-library/user-event";
import { LocalModelsPanel } from "./local-models-panel";

const mocks = vi.hoisted(() => ({
  listLocalModels: vi.fn(),
  importLocalModel: vi.fn(),
  updateLocalModel: vi.fn(),
  startLocalModel: vi.fn(),
  stopLocalModel: vi.fn(),
  checkLocalModelTools: vi.fn(),
}));
setApiInstance(mocks as unknown as ApiClient);
vi.mock("@multica/core/hooks", () => ({
  useWorkspaceId: () => "workspace",
}));
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});
const model = {
  id: "11111111-1111-4111-8111-111111111111",
  name: "My local researcher",
  bytes: 1024 ** 3,
  gpu_layers: -1,
  context_size: 8192,
  state: "ready",
  active_requests: 0,
};
const engine = {
  supported: true,
  installed: true,
  version: "test",
  platform: "windows/amd64",
};
function render(models: unknown[] = []) {
  mocks.listLocalModels.mockResolvedValue({ enabled: true, engine, models });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  renderWithI18n(
    <QueryClientProvider client={client}>
      <LocalModelsPanel />
    </QueryClientProvider>,
  );
}

it("stops the selected model and offers an explicit tool check", async () => {
  render([model]);
  fireEvent.click(await screen.findByRole("button", { name: "Stop" }));
  await waitFor(() =>
    expect(mocks.stopLocalModel).toHaveBeenCalledWith(model.id),
  );
  expect(
    screen.getByRole("button", { name: "Check tools" }),
  ).toBeInTheDocument();
});

it("keeps Stop available while a tool check is waiting", async () => {
  mocks.checkLocalModelTools.mockImplementation(() => new Promise(() => {}));
  render([model]);
  fireEvent.click(await screen.findByRole("button", { name: "Check tools" }));
  await waitFor(() =>
    expect(mocks.checkLocalModelTools).toHaveBeenCalledWith(model.id),
  );
  const stop = screen.getByRole("button", { name: "Stop" });
  expect(stop).toBeEnabled();
  fireEvent.click(stop);
  await waitFor(() =>
    expect(mocks.stopLocalModel).toHaveBeenCalledWith(model.id),
  );
});

it("imports a user-named GGUF and applies its settings without starting it", async () => {
  render();
  mocks.importLocalModel.mockResolvedValue({ ...model, name: "Researcher" });
  mocks.updateLocalModel.mockResolvedValue(model);
  fireEvent.click(await screen.findByRole("button", { name: "Add model" }));
  const name = screen.getByLabelText("Model name");
  fireEvent.change(name, { target: { value: "Researcher" } });
  const file = new File(["GGUF fixture"], "custom.gguf");
  await userEvent.upload(screen.getByLabelText("GGUF file"), file);
  const form = name.closest("form")!;
  const submit = screen.getByRole("button", {
    name: "Import model",
  }) as HTMLButtonElement;
  expect(submit.form).toBe(form);
  // jsdom does not integrate user-event's FileList with native required-file
  // validation. Submit the associated form after exercising the file picker.
  fireEvent.submit(form);
  await waitFor(() =>
    expect(mocks.importLocalModel).toHaveBeenCalledWith(
      "Researcher",
      file,
      expect.any(AbortSignal),
      expect.any(Function),
    ),
  );
  await waitFor(() =>
    expect(mocks.updateLocalModel).toHaveBeenCalledWith(model.id, {
      name: "Researcher",
      context_size: 8192,
      gpu_layers: 0,
    }),
  );
  expect(mocks.startLocalModel).not.toHaveBeenCalled();
});

it("explains disabled host opt-in without starting or installing", async()=>{
 mocks.listLocalModels.mockResolvedValue({enabled:false,models:[]});
 const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
 renderWithI18n(<QueryClientProvider client={client}><LocalModelsPanel/></QueryClientProvider>);
 fireEvent.click(await screen.findByText("Local models"));
 expect(await screen.findByText(/MULTICA_LOCAL_MODELS_ROOT/)).toBeVisible();
 expect(mocks.startLocalModel).not.toHaveBeenCalled();
 expect(screen.queryByRole("button",{name:/Install/})).not.toBeInTheDocument();
});
