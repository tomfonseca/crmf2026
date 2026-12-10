import { render, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { BarChart, HourlySalesChart } from "./charts";

type ChartOptions = {
  series: {
    type: string;
    data: (number | null)[];
    markPoint: { data: { name: string; coord: number[] }[] };
  }[];
  tooltip: { valueFormatter: (value: number, index: number) => string };
};
const canvas = vi.hoisted(() =>
  vi.fn((_props: { option: ChartOptions }) => null),
);
vi.mock("./ChartCanvas", () => ({ default: canvas }));

it("preserves known zero, negative values and null gaps as distinct bar states", async () => {
  render(
    <BarChart
      theme="light"
      label="Vendas recebidas"
      data={[
        { label: "Jan", value: 0 },
        { label: "Fev", value: -12.5 },
        { label: "Mar", value: null },
      ]}
      formattedValues={["R$ 0,00", "-R$ 12,50", "Sem dados"]}
    />,
  );
  await waitFor(() => expect(canvas).toHaveBeenCalled());
  const props = canvas.mock.calls.at(-1)![0];
  expect(props.option.series[0].type).toBe("bar");
  expect(props.option.series[0].data).toEqual([0, -12.5, null]);
  expect(props.option.series[0].markPoint.data).toEqual([
    { name: "Mar: Sem dados", coord: [2, 0] },
  ]);
  expect(props.option.tooltip.valueFormatter(-12.5, 1)).toBe("-R$ 12,50");
});

it("keeps hourly gaps and zeros distinct in today's bars and D-7 line", async () => {
  canvas.mockClear();
  render(
    <HourlySalesChart
      theme="dark"
      hours={[
        {
          hour: 7,
          net: "0.0000",
          previous_net: "-12.5000",
          in_progress: false,
        },
        { hour: 8, net: null, previous_net: null, in_progress: true },
      ]}
    />,
  );
  await waitFor(() => expect(canvas).toHaveBeenCalled());
  const { option } = canvas.mock.calls.at(-1)![0];
  expect(option.series[0].type).toBe("bar");
  expect(option.series[0].data).toEqual([0, null]);
  expect(option.series[1].type).toBe("line");
  expect(option.series[1].data).toEqual([-12.5, null]);
});
