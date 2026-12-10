import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import {
  AuthFailure,
  AuthPortal,
  type AuthClient,
  type Identity,
} from "@crmf/auth";
import { LiveDashboard } from "./LiveDashboard";
import type { OverviewClient } from "./overview-client";
import {
  overviewIdentity,
  overviewReport,
} from "../../../test/overview-fixtures";
import {
  dashIdentity,
  dashReport,
  dashStores,
} from "../../../test/dash-fixtures";
vi.mock("@crmf/charts", () => ({
  BarChart: () => null,
  Donut: () => null,
  HourlySalesChart: () => null,
  DailySalesChart: () => <p>Gráfico diário</p>,
}));
function workspace(
  overview: OverviewClient,
  identity: Identity = overviewIdentity,
  onExpired = vi.fn(),
) {
  const auth: AuthClient = {
    realm: "tenant",
    identity: async () => identity,
    login: async () => {
      throw Error("unused");
    },
    passkey: async () => {
      throw Error("unused");
    },
    logout: async () => {},
  };
  const historical = vi.fn(async (_scope: Identity, from: string, to: string) =>
    dashReport(from, to),
  );
  render(
    <AuthPortal
      client={auth}
      title="Test"
      renderWorkspace={(actions) => (
        <LiveDashboard
          client={{ read: historical }}
          overview={overview}
          theme="light"
          toggleTheme={() => {}}
          actions={actions}
          onExpired={onExpired}
        />
      )}
    />,
  );
  return historical;
}
beforeEach(() => {
  window.history.replaceState(null, "", "/visao-geral?month=2026-11");
  localStorage.clear();
});
it("loads only the overview, preserves URL filters and missing modules", async () => {
  const read = vi.fn(
    async (_scope: Identity, from: string, to: string, stores: string[]) =>
      overviewReport(from, to, stores),
  );
  const old = workspace({ read });
  expect(await screen.findByText(/2 de 2 lojas com valores/)).toBeVisible();
  expect(old).not.toHaveBeenCalled();
  expect(screen.getByText("Categorias indisponíveis")).toBeVisible();
  fireEvent.change(
    screen.getByRole("combobox", { name: "Lojas da visão geral" }),
    { target: { value: dashStores[0] } },
  );
  await waitFor(() =>
    expect(read).toHaveBeenLastCalledWith(
      expect.anything(),
      "2026-11-01",
      "2026-11-30",
      [dashStores[0]],
      expect.anything(),
    ),
  );
  expect(window.location.search).toContain(`stores=${dashStores[0]}`);
  expect(await screen.findByText(/1 de 1 lojas com valores/)).toBeVisible();
  fireEvent.click(
    screen.getByRole("button", { name: /Limpar filtro de lojas/ }),
  );
  expect(await screen.findByText(/2 de 2 lojas com valores/)).toBeVisible();
});
it("hides all financial data on failed refresh and never replaces errors with zeros", async () => {
  let fail = false;
  workspace({
    read: async () => {
      if (fail) throw new AuthFailure(503);
      return overviewReport();
    },
  });
  expect(await screen.findByText(/2 de 2 lojas com valores/)).toBeVisible();
  fail = true;
  fireEvent.click(screen.getByRole("button", { name: "Atualizar" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Nenhum dado de demonstração",
  );
  expect(screen.queryByText("Venda líquida")).not.toBeInTheDocument();
});
it("denies employee overview without calling its API", async () => {
  const read = vi.fn(async () => overviewReport());
  workspace({ read }, dashIdentity);
  expect(await screen.findByText("Visão geral restrita")).toBeVisible();
  expect(read).not.toHaveBeenCalled();
  expect(
    screen.queryByRole("link", { name: "Visão geral" }),
  ).not.toBeInTheDocument();
});
it("lands administrators on overview at root", async () => {
  window.history.replaceState(null, "", "/");
  workspace({
    read: async (_s, from, to, ids) => overviewReport(from, to, ids),
  });
  expect(
    await screen.findByRole("heading", { name: "Visão geral" }),
  ).toBeVisible();
});
