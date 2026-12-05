import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LiveGoals, LivePerformance } from "./LivePages";
import { dashReport } from "../../../test/dash-fixtures";
vi.mock("@crmf/charts", () => ({ BarChart: () => null, Donut: () => null }));
describe("API-backed Dash pages", () => {
  it("feeds the existing KPI cards in store mode without adding a received-data board", () => {
    const report = dashReport("2026-04-01", "2026-04-30");
    report.metric_basis = "store";
    report.metrics = {
      ...report.metrics,
      status: "partial",
      net: "90.0000",
      coupons: "4.0000",
      store_net: "90.0000",
      store_coupons: "4.0000",
      ticket: "22.5000",
    };
    render(
      <LivePerformance
        report={report}
        annual={report}
        theme="light"
        year={2026}
        onGoals={() => {}}
      />,
    );
    const cards = document.querySelector(".performance-kpis")!;
    expect(
      within(cards as HTMLElement).getByText(/^R\$\s90,00$/),
    ).toBeVisible();
    expect(within(cards as HTMLElement).getByText(/22,50/)).toBeVisible();
    expect(within(cards as HTMLElement).getByText("4")).toBeVisible();
    expect(
      screen.queryByRole("region", { name: /Dados recebidos/ }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByText("Vendedor ainda não vem do ERP", { exact: true }),
    ).toBeVisible();
    const comparison = screen.getByRole("table", {
      name: "Comparativo pessoal e loja",
    });
    const net = within(comparison).getByRole("row", { name: /Venda líquida/ });
    expect(within(net).getAllByRole("cell")[0]).toHaveTextContent(
      "Indisponível",
    );
    expect(within(net).getAllByRole("cell")[1]).toHaveTextContent(/R\$\s90,00/);
  });
  it("shows truthful empty states without a fictitious person, sale, goal or offline claim", () => {
    const report = dashReport("2026-01-01", "2026-01-31");
    render(
      <LivePerformance
        report={report}
        annual={report}
        theme="light"
        year={2026}
        onGoals={() => {}}
      />,
    );
    expect(
      screen.getByRole("heading", { name: "Desempenho no ano" }),
    ).toBeVisible();
    expect(screen.queryByText(/Pericles/)).not.toBeInTheDocument();
    expect(screen.queryByText("R$ 0,00")).not.toBeInTheDocument();
    expect(screen.getByText("Série anual sem dados confirmados")).toBeVisible();
    expect(screen.getAllByText("Indisponível").length).toBeGreaterThan(5);
  });
  it("renders actual decimal units and preserves negative values and known zero", () => {
    const report = dashReport("2026-01-01", "2026-01-31", undefined, true);
    report.metrics.net = "-1.2345";
    report.metrics.ticket = "0.0000";
    render(
      <LivePerformance
        report={report}
        annual={report}
        theme="dark"
        year={2026}
        onGoals={() => {}}
      />,
    );
    expect(screen.getAllByText(/-R\$\s1,23/).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/R\$\s0,00/).length).toBeGreaterThan(0);
    expect(
      screen.getAllByText(/Valor recebido · parcial/).length,
    ).toBeGreaterThan(0);
  });
  it("filters, sorts and paginates scoped goal rows without inventing projections", () => {
    render(
      <LiveGoals
        report={dashReport("2026-01-01", "2026-01-31", undefined, true)}
        theme="light"
      />,
    );
    const table = screen.getByRole("table", { name: /Minhas metas/ });
    expect(within(table).getAllByRole("row")).toHaveLength(8);
    expect(screen.getByText("1–6 de 7 registros")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Próxima página" }));
    expect(screen.getByText("7–7 de 7 registros")).toBeVisible();
    expect(within(table).getAllByRole("row")).toHaveLength(3);
    fireEvent.change(
      screen.getByRole("searchbox", { name: "Buscar na tabela" }),
      { target: { value: "sintetico 7" } },
    );
    expect(screen.getByText(/1–1 de 1 registros/)).toBeVisible();
    expect(screen.getByRole("button", { name: "Exportar CSV" })).toBeEnabled();
    fireEvent.click(screen.getByRole("button", { name: /Líquido/ }));
    expect(
      screen.getByRole("columnheader", { name: /Líquido/ }),
    ).toHaveAttribute("aria-sort", "ascending");
    expect(
      screen.getAllByText(/Calendário não homologado/).length,
    ).toBeGreaterThan(0);
  });
  it("does not enable CSV without the live export capability", () => {
    const report = dashReport("2026-01-01", "2026-01-31", undefined, true);
    report.export_allowed = false;
    render(<LiveGoals report={report} theme="light" />);
    expect(screen.getByRole("button", { name: "Exportar CSV" })).toBeDisabled();
  });
});
