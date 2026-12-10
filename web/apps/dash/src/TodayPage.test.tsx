import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  AuthFailure,
  AuthPortal,
  type AuthClient,
  type Identity,
} from "@crmf/auth";
import { LiveDashboard } from "./LiveDashboard";
import type { TodayClient } from "./today-client";
import {
  dashIdentity,
  dashReport,
  dashStores,
} from "../../../test/dash-fixtures";
import { todayReport } from "../../../test/today-fixtures";
vi.mock("@crmf/charts", () => ({
  BarChart: () => null,
  Donut: () => null,
  HourlySalesChart: () => <p>Gráfico horário</p>,
}));
const auth: AuthClient = {
  realm: "tenant",
  identity: async () => dashIdentity,
  login: async () => {
    throw Error("unused");
  },
  passkey: async () => {
    throw Error("unused");
  },
  logout: async () => {},
};
function workspace(today: TodayClient, onExpired = vi.fn()) {
  const read = vi.fn(
    async (_scope: Identity, from: string, to: string, store?: string) =>
      dashReport(from, to, store),
  );
  render(
    <AuthPortal
      client={auth}
      title="Test"
      renderWorkspace={(actions) => (
        <LiveDashboard
          client={{ read }}
          today={today}
          theme="light"
          toggleTheme={() => {}}
          actions={actions}
          onExpired={onExpired}
        />
      )}
    />,
  );
  return read;
}
beforeEach(() => {
  window.history.replaceState(null, "", "/hoje");
  localStorage.clear();
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});
it("loads only today's API and filters a URL-addressable store", async () => {
  const read = vi.fn(async (_scope: Identity, store?: string) =>
    todayReport(store),
  );
  const historical = workspace({ read });
  expect(await screen.findByText(/2 de 2 lojas com valores/)).toBeVisible();
  expect(historical).not.toHaveBeenCalled();
  expect(
    screen.queryByRole("combobox", { name: /^Mês$/ }),
  ).not.toBeInTheDocument();
  fireEvent.change(screen.getByRole("combobox", { name: "Loja de hoje" }), {
    target: { value: dashStores[0] },
  });
  await waitFor(() =>
    expect(read).toHaveBeenLastCalledWith(
      expect.anything(),
      dashStores[0],
      expect.anything(),
    ),
  );
  expect(window.location.search).toBe(`?store=${dashStores[0]}`);
  expect((await screen.findAllByText(/25,0% vs/)).length).toBeGreaterThan(0);
});
it("removes values on failed refresh and displays the locked plan state", async () => {
  let error: AuthFailure | undefined;
  workspace({
    read: async () => {
      if (error) throw error;
      return todayReport();
    },
  });
  expect((await screen.findAllByText(/R\$\s50,00/)).length).toBeGreaterThan(0);
  error = new AuthFailure(503);
  fireEvent.click(screen.getByRole("button", { name: "Atualizar" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Nenhum dado de demonstração",
  );
  expect(screen.queryByText(/R\$\s50,00/)).not.toBeInTheDocument();
  error = new AuthFailure(403, "module_not_in_plan");
  fireEvent.click(screen.getByRole("button", { name: "Tentar novamente" }));
  expect(
    await screen.findByText("Hoje não faz parte do plano da sua rede"),
  ).toBeVisible();
});
it("uses explicit empty states without inventing zeros or offline status", async () => {
  workspace({ read: async () => todayReport(undefined, false) });
  expect(await screen.findByText(/0 de 2 lojas com valores/)).toBeVisible();
  expect(screen.queryByText(/R\$\s0,00/)).not.toBeInTheDocument();
  expect(screen.getAllByText("Sem recebimento")).toHaveLength(2);
});
it("handles expired sessions and clears queries when the page is concealed", async () => {
  const expired = vi.fn();
  workspace(
    {
      read: async () => {
        throw new AuthFailure(401);
      },
    },
    expired,
  );
  await waitFor(() => expect(expired).toHaveBeenCalled());
  fireEvent(window, new Event("pagehide"));
  expect(screen.getByText(/Conteúdo oculto/)).toBeVisible();
  expect(
    screen.queryByRole("combobox", { name: "Loja de hoje" }),
  ).not.toBeInTheDocument();
});
