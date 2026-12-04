import {
  render,
  screen,
  fireEvent,
  waitFor,
  act,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, expect, test, vi } from "vitest";
import { Devices } from "./Devices";
import {
  createDevelopmentDevices,
  developmentOverview,
} from "./device-development";
import { StoreFailure } from "./stores-client";
function setup(
  writable = true,
  configure?: (clients: ReturnType<typeof createDevelopmentDevices>) => void,
) {
  const clients = createDevelopmentDevices();
  configure?.(clients);
  const overview = vi.spyOn(clients.syncClient, "overview");
  const expired = vi.fn(),
    navigate = vi.fn();
  const cache = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  render(
    <QueryClientProvider client={cache}>
      <Devices
        networks={clients.networks}
        client={clients.syncClient}
        canWrite={writable}
        navigate={navigate}
        onExpired={expired}
      />
    </QueryClientProvider>,
  );
  return { ...clients, overview, expired, navigate };
}
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  localStorage.clear();
});
test("lists one row per store including none, pending and every sync state", async () => {
  setup();
  await screen.findByRole("table");
  for (const label of [
    "Em dia",
    "Atrasado",
    "Sem contato",
    "Carga inicial",
    "Em inspeção",
    "Sem dispositivo",
  ])
    expect(screen.getAllByText(label).length).toBeGreaterThan(0);
  expect(screen.getAllByRole("row")).toHaveLength(8);
  expect(screen.getByRole("link", { name: "Cadastrar" })).toBeVisible();
});
test("support can read without enrollment actions", async () => {
  setup(false);
  await screen.findByRole("table");
  expect(screen.queryByRole("button", { name: /Novo dispositivo/ })).toBeNull();
  expect(screen.queryByRole("link", { name: "Cadastrar" })).toBeNull();
});
test("counter filters are server-side; search and pagination never reuse previous results", async () => {
  const { overview } = setup();
  await screen.findByRole("table");
  fireEvent.click(screen.getByRole("button", { name: /Atrasados/ }));
  await waitFor(() =>
    expect(overview).toHaveBeenLastCalledWith(
      expect.objectContaining({ status: "attention", cursor: "" }),
      expect.any(AbortSignal),
    ),
  );
  fireEvent.change(
    screen.getByRole("textbox", { name: "Buscar loja, filial ou dispositivo" }),
    { target: { value: "inexistente" } },
  );
  await screen.findByText("Nenhum resultado para estes filtros.");
});
test("errors are distinct from empty pages and session expiry is propagated", async () => {
  const { overview, expired } = setup();
  await screen.findByRole("table");
  overview.mockRejectedValue(new StoreFailure(401));
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "fail" } });
  await screen.findByRole("alert");
  await waitFor(() => expect(expired).toHaveBeenCalled());
  expect(screen.queryByText("Nenhum resultado para estes filtros.")).toBeNull();
});
test.each(["empty", "no-devices", "filtered", "pagination"] as const)(
  "renders %s state",
  async (state) => {
    const { overview } = setup();
    await screen.findByRole("table");
    const page = developmentOverview();
    if (state === "empty") {
      page.items = [];
      page.counters.all = 0;
    }
    if (state === "no-devices")
      page.items = page.items.map((r) => ({
        ...r,
        device: { status: "none" },
        sync_state: "none",
      }));
    if (state === "filtered") page.items = [];
    if (state === "pagination") page.next_cursor = "page2";
    overview.mockResolvedValue(page);
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "refresh" },
    });
    if (state === "empty")
      await screen.findByText("Esta rede ainda não tem lojas");
    if (state === "filtered")
      await screen.findByText("Nenhum resultado para estes filtros.");
    if (state === "no-devices")
      await waitFor(() =>
        expect(screen.getAllByText("Sem dispositivo")).toHaveLength(7),
      );
    if (state === "pagination") {
      fireEvent.click(
        await screen.findByRole("button", { name: "Próxima página" }),
      );
      await waitFor(() =>
        expect(overview).toHaveBeenLastCalledWith(
          expect.objectContaining({ cursor: "page2" }),
          expect.any(AbortSignal),
        ),
      );
    }
  },
);
test("remembers a network even when it is on a later options page", async () => {
  const remembered = "00000000-0000-7000-8000-000000000099";
  localStorage.setItem("crmf.device.network", remembered);
  const { overview } = setup(true, (clients) => {
    const original = clients.networks.list;
    clients.networks.list = async (after, signal) => {
      const page = await original("", signal);
      return after
        ? {
            items: [
              { ...page.items[0], id: remembered, legal_name: "Rede lembrada" },
            ],
          }
        : { ...page, next_cursor: "next" };
    };
  });
  await screen.findByRole("table");
  expect(
    screen.getByRole("combobox", { name: "Rede dos dispositivos" }),
  ).toHaveValue(remembered);
  expect(overview).toHaveBeenCalledWith(
    expect.objectContaining({ tenant_id: remembered }),
    expect.any(AbortSignal),
  );
  expect(localStorage.getItem("crmf.device.network")).toBe(remembered);
});
test("polls every 15 seconds, pauses hidden and resumes visible", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const { overview } = setup();
  await screen.findByRole("table");
  await act(async () => {
    await vi.advanceTimersByTimeAsync(15000);
  });
  expect(overview).toHaveBeenCalledTimes(2);
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  act(() => document.dispatchEvent(new Event("visibilitychange")));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(45000);
  });
  expect(overview).toHaveBeenCalledTimes(2);
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
  act(() => document.dispatchEvent(new Event("visibilitychange")));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(15000);
  });
  expect(overview).toHaveBeenCalledTimes(3);
});
