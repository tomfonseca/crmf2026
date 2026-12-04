import { fireEvent, render, screen, within } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import {
  BarChart,
  Button,
  DataTable,
  Filters,
  StateCard,
  Tabs,
  stateCatalog,
} from "./foundation";
import { KpiCard } from "./components";

test("missing KPIs stay textual and use the unavailable treatment", () => {
  for (const value of ["Sem dados", "Sem base", "Indisponível"]) {
    const { unmount } = render(
      <KpiCard label="CMV" value={value} hint="Custo ainda não validado" />,
    );
    expect(screen.getByText(value)).toHaveClass("is-unavailable");
    expect(screen.queryByText("R$ 0,00")).not.toBeInTheDocument();
    unmount();
  }
});
test("bars distinguish absent data from a confirmed zero and offer a semantic table", () => {
  render(
    <BarChart
      title="Venda por dia"
      summary="Exemplo sintético"
      data={[
        { label: "01/11", value: null },
        { label: "02/11", value: 0, comparison: 10 },
      ]}
    />,
  );
  expect(screen.getByRole("img")).toHaveAccessibleName(
    /01\/11: Sem dados; 02\/11: 0/,
  );
  expect(document.querySelectorAll(".ds-bar-missing")).toHaveLength(1);
  expect(document.querySelectorAll(".ds-bar")).toHaveLength(1);
  expect(document.querySelector(".ds-bar-comparison")).toBeInTheDocument();
  expect(screen.getByText("Ver como tabela")).toBeInTheDocument();
  expect(screen.getByText("Sem dados")).toBeInTheDocument();
});
test("table uses row headers and explicit numeric alignment", () => {
  render(
    <DataTable
      caption="Lojas"
      headings={["Loja", "Venda"]}
      numeric={[1]}
      rows={[["Exemplo", "Sem dados"]]}
    />,
  );
  expect(screen.getByRole("table")).toHaveAccessibleName("Lojas");
  expect(screen.getByRole("rowheader")).toHaveAttribute("scope", "row");
  expect(screen.getByRole("cell")).toHaveClass("is-numeric");
  expect(screen.getByRole("region")).toHaveAttribute("tabindex", "0");
});
test("tabs support roving focus, arrows, Home and End without nested views", () => {
  render(
    <Tabs
      label="Visões"
      tabs={[
        { id: "one", label: "Vendas", content: "Conteúdo um" },
        { id: "two", label: "Detalhes", content: "Conteúdo dois" },
      ]}
    />,
  );
  const tabs = screen.getAllByRole("tab");
  expect(tabs[0]).toHaveAttribute("aria-selected", "true");
  fireEvent.keyDown(tabs[0], { key: "ArrowRight" });
  expect(tabs[1]).toHaveFocus();
  expect(tabs[1]).toHaveAttribute("aria-selected", "true");
  expect(screen.getByRole("tabpanel")).toHaveTextContent("Conteúdo dois");
  fireEvent.keyDown(tabs[1], { key: "Home" });
  expect(tabs[0]).toHaveFocus();
  fireEvent.keyDown(tabs[0], { key: "End" });
  expect(tabs[1]).toHaveFocus();
});
test("applied filters are removable and clearing is delegated to the owner", () => {
  const remove = vi.fn(),
    clear = vi.fn();
  render(
    <Filters
      applied={[{ id: "store", label: "Loja Exemplo", onRemove: remove }]}
      onClear={clear}
    >
      <label>
        Loja
        <select>
          <option>Exemplo</option>
        </select>
      </label>
    </Filters>,
  );
  fireEvent.click(
    screen.getByRole("button", { name: "Remover filtro Loja Exemplo" }),
  );
  expect(remove).toHaveBeenCalledOnce();
  fireEvent.click(screen.getByRole("button", { name: "Limpar filtros" }));
  expect(clear).toHaveBeenCalledOnce();
});
test("catalog has all 23 named states and never turns API error into zero", () => {
  render(
    <>
      {stateCatalog.map((state, index) => (
        <StateCard key={state.title} index={index} />
      ))}
    </>,
  );
  expect(screen.getAllByRole("article")).toHaveLength(23);
  expect(screen.getByRole("heading", { name: /12 Erro de API/ })).toBeVisible();
  const failure = screen
    .getByRole("heading", { name: /12 Erro de API/ })
    .closest("article")!;
  expect(within(failure).getByRole("alert")).toHaveTextContent(
    "Não foi possível carregar",
  );
  expect(failure).not.toHaveTextContent("R$ 0,00");
  expect(screen.getByRole("button", { name: "Salvando…" })).toBeDisabled();
});
test("destructive action is explicit and pending buttons cannot submit", () => {
  render(
    <Button variant="destructive" disabled>
      Revogar dispositivo
    </Button>,
  );
  expect(screen.getByRole("button")).toHaveClass("ds-button--destructive");
  expect(screen.getByRole("button")).toHaveAttribute("type", "button");
  expect(screen.getByRole("button")).toBeDisabled();
});
