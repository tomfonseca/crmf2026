import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AuthFailure, AuthPortal, type AuthClient } from "@crmf/auth";
import { LiveDashboard } from "./LiveDashboard";
import { type DashClient, type DashReport } from "./live-client";
import { dashIdentity, dashReport } from "../../../test/dash-fixtures";
vi.mock("@crmf/charts", () => ({ BarChart: () => null, Donut: () => null }));
const authClient: AuthClient = {
  realm: "tenant",
  identity: async () => dashIdentity,
  login: async () => {
    throw new Error("not used");
  },
  passkey: async () => {
    throw new Error("not used");
  },
  logout: async () => {},
};
function workspace(client: DashClient, onExpired = vi.fn()) {
  return render(
    <AuthPortal
      client={authClient}
      title="Dash test"
      renderWorkspace={(actions) => (
        <LiveDashboard
          client={client}
          theme="light"
          toggleTheme={() => {}}
          actions={actions}
          onExpired={onExpired}
        />
      )}
    />,
  );
}
beforeEach(() => {
  window.history.replaceState(null, "", "/meu-desempenho");
  localStorage.clear();
});
afterEach(() => vi.restoreAllMocks());
describe("live workspace lifecycle", () => {
  it("defaults to the store calendar and honors a subsequent period change", async () => {
    const client: DashClient = {
      read: vi.fn(async (_scope, from, to, store) => {
        const report = dashReport(from, to, store);
        report.metric_basis = "store";
        report.history_from = "2025-12-01";
        for (const storeOption of report.store_options)
          storeOption.today = "2026-12-04";
        return report;
      }),
    };
    workspace(client);
    expect(
      // Auth readiness and report loading can exceed the default 1s under load.
      await screen.findByRole(
        "heading",
        { name: "Desempenho da loja" },
        { timeout: 3000 },
      ),
    ).toBeVisible();
    await waitFor(() =>
      expect(client.read).toHaveBeenCalledWith(
        expect.anything(),
        "2026-12-01",
        "2026-12-31",
        undefined,
        expect.anything(),
      ),
    );
    fireEvent.change(screen.getByRole("combobox", { name: /^Mês$/ }), {
      target: { value: "9" },
    });
    await waitFor(() =>
      expect(client.read).toHaveBeenCalledWith(
        expect.anything(),
        "2026-09-01",
        "2026-09-30",
        undefined,
        expect.anything(),
      ),
    );
    fireEvent.change(screen.getByRole("combobox", { name: "Ano" }), {
      target: { value: "2025" },
    });
    await waitFor(() =>
      expect(client.read).toHaveBeenCalledWith(
        expect.anything(),
        "2025-12-01",
        "2025-12-31",
        undefined,
        expect.anything(),
      ),
    );
    expect(
      screen.queryByRole("region", { name: /Dados recebidos/ }),
    ).not.toBeInTheDocument();
  });
  it("loads the personal API and keeps all business data out of browser storage", async () => {
    const client: DashClient = {
      read: vi.fn(async (_scope, from, to, store) =>
        dashReport(from, to, store),
      ),
    };
    workspace(client);
    expect(
      await screen.findByText(/Ainda não recebemos dados de vendas/),
    ).toBeVisible();
    expect(client.read).toHaveBeenCalled();
    expect(screen.getByRole("combobox", { name: "Loja" })).toHaveTextContent(
      "Loja sintética 1",
    );
    expect(localStorage.length).toBeLessThanOrEqual(1);
    expect(
      Object.values(localStorage).every((v) => v === "light" || v === "dark"),
    ).toBe(true);
  });
  it("does not retain previous financial figures after a failed refresh", async () => {
    let fail = false;
    const client: DashClient = {
      read: vi.fn(async (_scope, from, to, store) => {
        if (fail) throw new AuthFailure(503);
        return dashReport(from, to, store, true);
      }),
    };
    workspace(client);
    expect((await screen.findAllByText(/R\$\s7,00/)).length).toBeGreaterThan(0);
    fail = true;
    fireEvent.click(screen.getByRole("button", { name: "Atualizar" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Nenhum dado de demonstração",
    );
    expect(screen.queryByText(/R\$\s7,00/)).not.toBeInTheDocument();
  });
  it("cancels replaced filters and ignores a late response from the old period", async () => {
    const current = new Date().getUTCMonth() + 1,
      first = current === 1 ? 2 : 1,
      second = current === 3 ? 4 : 3;
    let resolveOld: ((value: DashReport) => void) | undefined,
      oldSignal: AbortSignal | undefined;
    const client: DashClient = {
      read: vi.fn(async (_scope, from, to, store, signal) => {
        if (
          Number(from.slice(5, 7)) === first &&
          to.slice(5, 7) === from.slice(5, 7)
        ) {
          oldSignal = signal;
          return new Promise<DashReport>((resolve) => {
            resolveOld = resolve;
          });
        }
        return dashReport(from, to, store, true);
      }),
    };
    workspace(client);
    await screen.findByRole("heading", { name: "Leitura do mês" });
    fireEvent.change(screen.getByRole("combobox", { name: "Mês" }), {
      target: { value: String(first) },
    });
    await waitFor(() => expect(resolveOld).toBeDefined());
    fireEvent.change(screen.getByRole("combobox", { name: "Mês" }), {
      target: { value: String(second) },
    });
    await screen.findByRole("heading", { name: "Leitura do mês" });
    expect(oldSignal?.aborted).toBe(true);
    const old = dashReport(
      `${new Date().getUTCFullYear()}-${String(first).padStart(2, "0")}-01`,
      `${new Date().getUTCFullYear()}-${String(first).padStart(2, "0")}-28`,
      undefined,
      true,
    );
    old.metrics.net = "9999.0000";
    resolveOld?.(old);
    await waitFor(() =>
      expect(screen.queryByText(/9\.999,00/)).not.toBeInTheDocument(),
    );
    expect(screen.getByRole("combobox", { name: "Mês" })).toHaveValue(
      String(second),
    );
  });
  it("scrubs the workspace on hide and requires a new identity check on return", async () => {
    const onExpired = vi.fn(),
      client: DashClient = {
        read: async (_scope, from, to, store) =>
          dashReport(from, to, store, true),
      };
    workspace(client, onExpired);
    await screen.findByRole("heading", { name: "Leitura do mês" });
    const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    fireEvent(document, new Event("visibilitychange"));
    expect(await screen.findByText(/Conteúdo oculto/)).toBeVisible();
    expect(screen.queryByText(/R\$\s7,00/)).not.toBeInTheDocument();
    hidden.mockReturnValue(false);
    fireEvent(document, new Event("visibilitychange"));
    expect(onExpired).toHaveBeenCalledTimes(1);
  });
  it("returns an expired response to the auth portal instead of showing cached indicators", async () => {
    const onExpired = vi.fn();
    workspace(
      {
        read: async () => {
          throw new AuthFailure(401);
        },
      },
      onExpired,
    );
    await waitFor(() => expect(onExpired).toHaveBeenCalledTimes(1));
    expect(
      screen.queryByRole("heading", { name: "Leitura do mês" }),
    ).not.toBeInTheDocument();
  });
});
