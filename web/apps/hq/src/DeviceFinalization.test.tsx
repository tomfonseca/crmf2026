import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { expect, test, vi } from "vitest";
import { DeviceSetupPanel } from "./DeviceSetupPanel";
import { DeviceWorkspace } from "./DeviceWorkspace";
import {
  createDevelopmentDevices,
  developmentDevice,
  developmentOverview,
  developmentStore,
} from "./device-development";
import { StoreFailure } from "./stores-client";

function wizard(pending = true) {
  const clients = createDevelopmentDevices();
  const setup = clients.devices.setup!;
  const device = { ...developmentDevice, status: "pending" as const };
  const list = vi.spyOn(setup, "list").mockResolvedValue({
    items: pending ? [device] : [],
    email_available: false,
  });
  const cancel = vi.spyOn(setup, "cancel");
  const navigate = vi.fn();
  const cache = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  render(
    <QueryClientProvider client={cache}>
      <DeviceSetupPanel
        store={developmentStore}
        client={setup}
        canWrite
        onExpired={vi.fn()}
        navigate={navigate}
      />
    </QueryClientProvider>,
  );
  return { setup, list, cancel, navigate };
}
test("cancellation confirms once, refreshes caches and leaves no dirty form blocking navigation", async () => {
  const { list, cancel, navigate } = wizard();
  cancel.mockImplementation(async () => {
    list.mockResolvedValue({ items: [], email_available: false });
  });
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Cancelar cadastro",
    }),
  );
  expect(cancel).not.toHaveBeenCalled();
  const confirm = screen.getByRole("button", {
    name: "Confirmar cancelamento",
  });
  fireEvent.click(confirm);
  fireEvent.click(confirm);
  await waitFor(() => expect(navigate).toHaveBeenCalledWith("/devices"));
  expect(cancel).toHaveBeenCalledTimes(1);
  expect(
    document.querySelector('form[data-dirty="true"], form[data-saving="true"]'),
  ).toBeNull();
});
test("409 during cancellation reloads the paired device instead of cancelling or recreating it", async () => {
  const { list, cancel, setup } = wizard();
  cancel.mockImplementation(async () => {
    list.mockResolvedValue({
      items: [{ ...developmentDevice, status: "paired" }],
      email_available: false,
    });
    throw new StoreFailure(409);
  });
  const create = vi.spyOn(setup, "create");
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Cancelar cadastro",
    }),
  );
  fireEvent.click(
    screen.getByRole("button", { name: "Confirmar cancelamento" }),
  );
  await screen.findByRole("heading", { name: "Pareado" });
  expect(
    screen.queryByRole("button", { name: "Cancelar cadastro" }),
  ).toBeNull();
  expect(create).not.toHaveBeenCalled();
  expect(cancel).toHaveBeenCalledTimes(1);
});
test("source conflict uses platform metadata in the invalid field message", async () => {
  const { setup } = wizard(false);
  vi.spyOn(setup, "create").mockRejectedValue(
    new StoreFailure(409, "source_store_taken", {
      reason: "source_store_taken",
      store_id: developmentStore.id,
      store_name: "Outra loja sintética",
      store_code: "X1",
    }),
  );
  const source = await screen.findByRole("textbox", { name: "Filial no ERP" });
  fireEvent.change(source, { target: { value: "17" } });
  fireEvent.click(screen.getByRole("button", { name: "Continuar" }));
  await screen.findByText(
    "A filial 17 já pertence à loja Outra loja sintética (X1).",
  );
  expect(source).toHaveAttribute("aria-invalid", "true");
  expect(source).toHaveAccessibleDescription(
    "A filial 17 já pertence à loja Outra loja sintética (X1).",
  );
});
test("suggested device name follows the selected store in the search", async () => {
  const clients = createDevelopmentDevices();
  const rows = developmentOverview()
    .items.slice(0, 2)
    .map((r) => ({
      ...r,
      device: { status: "none" as const },
      source_store: undefined,
    }));
  vi.spyOn(clients.syncClient, "overview").mockResolvedValue({
    ...developmentOverview(),
    items: rows,
  });
  vi.spyOn(clients.devices.setup!, "list").mockResolvedValue({
    items: [],
    email_available: false,
  });
  render(
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: { queries: { retry: false, gcTime: 0 } },
        })
      }
    >
      <DeviceWorkspace
        route={"/devices/new?tenant_id=" + developmentStore.tenant_id}
        {...clients}
        canWrite
        navigate={vi.fn()}
        onExpired={vi.fn()}
      />
    </QueryClientProvider>,
  );
  fireEvent.focus(await screen.findByRole("combobox"));
  fireEvent.click(
    await screen.findByRole("option", {
      name: new RegExp(rows[0].store.name + ".*Sem dispositivo"),
    }),
  );
  await waitFor(() =>
    expect(
      screen.getByRole("textbox", { name: "Nome do dispositivo" }),
    ).toHaveValue("Servidor da loja " + rows[0].store.name),
  );
  fireEvent.focus(screen.getByRole("combobox"));
  fireEvent.click(
    screen.getByRole("option", {
      name: new RegExp(rows[1].store.name + ".*Sem dispositivo"),
    }),
  );
  await waitFor(() =>
    expect(
      screen.getByRole("textbox", { name: "Nome do dispositivo" }),
    ).toHaveValue("Servidor da loja " + rows[1].store.name),
  );
});
