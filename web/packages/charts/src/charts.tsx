import { lazy, Suspense } from "react";
import type { EChartsOption } from "echarts";
const Canvas = lazy(() => import("./ChartCanvas"));
const palette = [
  "#4c8be8",
  "#2fb344",
  "#f59f00",
  "#ae3ec9",
  "#2fb3a4",
  "#d6336c",
];
interface Point {
  label: string;
  value: number | null;
}
interface Props {
  data: Point[];
  label: string;
  currency?: boolean;
  theme: "dark" | "light";
  formattedValues?: string[];
}
const format = (value: number, currency: boolean) =>
  value.toLocaleString("pt-BR", {
    style: currency ? "currency" : "decimal",
    currency: currency ? "BRL" : undefined,
    maximumFractionDigits: currency ? 2 : 0,
  });
function Chart({ option, label }: { option: EChartsOption; label: string }) {
  return (
    <div className="chart" role="img" aria-label={label}>
      <Suspense fallback={<p role="status">Preparando gráfico…</p>}>
        <Canvas option={option} />
      </Suspense>
    </div>
  );
}
function base(theme: Props["theme"]): EChartsOption {
  return {
    animation: false,
    color: palette,
    textStyle: {
      fontFamily: "Inter, sans-serif",
      color: theme === "dark" ? "#a3a3a3" : "#737373",
    },
    aria: { enabled: true },
    grid: { top: 24, right: 24, bottom: 30, left: 80 },
  };
}
export function LineChart({
  data,
  label,
  currency = true,
  theme,
  formattedValues,
}: Props) {
  const color = "#066fd1";
  return (
    <Chart
      label={label}
      option={{
        ...base(theme),
        tooltip: {
          trigger: "axis",
          valueFormatter: (value, index) =>
            formattedValues?.[index] ??
            (typeof value === "number" ? format(value, currency) : "Sem base"),
        },
        xAxis: {
          type: "category",
          data: data.map((p) => p.label),
          axisTick: { show: false },
          axisLabel: { color: theme === "dark" ? "#a3a3a3" : "#737373" },
        },
        yAxis: {
          type: "value",
          axisLabel: {
            color: theme === "dark" ? "#a3a3a3" : "#737373",
            formatter: (v: number) =>
              currency
                ? `R$ ${v >= 1000 ? (v / 1000).toLocaleString("pt-BR") + " mil" : v.toLocaleString("pt-BR")}`
                : v.toLocaleString("pt-BR"),
          },
          splitLine: {
            lineStyle: { color: theme === "dark" ? "#333333" : "#f0f0f0" },
          },
        },
        series: [
          {
            type: "line",
            data: data.map((p) => p.value),
            smooth: false,
            symbolSize: 7,
            connectNulls: false,
            itemStyle: { color },
            lineStyle: { width: 3 },
            areaStyle: { color, opacity: 0.07 },
          },
        ],
      }}
    />
  );
}
export function BarChart({
  data,
  label,
  currency = true,
  theme,
  formattedValues,
}: Props) {
  return (
    <Chart
      label={label}
      option={{
        ...base(theme),
        tooltip: {
          trigger: "axis",
          valueFormatter: (v, index) =>
            formattedValues?.[index] ??
            (typeof v === "number" ? format(v, currency) : "Sem dados"),
        },
        xAxis: {
          type: "category",
          data: data.map((p) => p.label),
          axisTick: { show: false },
          axisLabel: { fontSize: 11 },
        },
        yAxis: {
          type: "value",
          axisLabel: {
            fontSize: 11,
            formatter: (v: number) =>
              currency
                ? `R$ ${Math.abs(v) >= 1000 ? (v / 1000).toLocaleString("pt-BR") + " mil" : v.toLocaleString("pt-BR")}`
                : v.toLocaleString("pt-BR"),
          },
          splitLine: {
            lineStyle: { color: theme === "dark" ? "#333333" : "#f0f0f0" },
          },
        },
        series: [
          {
            type: "bar",
            barMaxWidth: 48,
            itemStyle: { color: "#066fd1", borderRadius: [2, 2, 0, 0] },
            data: data.map((p) => p.value),
            // Annotation at the baseline, not a zero-valued bar.
            markPoint: {
              silent: true,
              symbol: "rect",
              symbolSize: [14, 5],
              label: { show: false },
              itemStyle: {
                color: "transparent",
                borderColor: theme === "dark" ? "#a3a3a3" : "#737373",
                borderType: "dashed",
                borderWidth: 1,
              },
              data: data.flatMap((p, index) =>
                p.value === null
                  ? [{ name: `${p.label}: Sem dados`, coord: [index, 0] }]
                  : [],
              ),
            },
          },
        ],
      }}
    />
  );
}
type ComparisonHour = {
  hour: number;
  net: string | null;
  previous_net: string | null;
  in_progress: boolean;
};
export function HourlySalesChart({
  hours,
  theme,
}: {
  hours: ComparisonHour[];
  theme: Props["theme"];
}) {
  return (
    <SalesComparisonChart
      hours={hours}
      theme={theme}
      label="Venda por hora: hoje e D-7. Valores exatos na tabela alternativa."
      labels={hours.map((h) => `${h.hour}h${h.in_progress ? "*" : ""}`)}
      names={["Hoje", "D-7"]}
    />
  );
}
export function DailySalesChart({
  days,
  theme,
}: {
  days: {
    day: string;
    net_sales: string | null;
    prev_net_sales: string | null;
  }[];
  theme: Props["theme"];
}) {
  return (
    <SalesComparisonChart
      theme={theme}
      label="Venda líquida por dia e mês anterior. Valores exatos na tabela alternativa."
      names={["Mês selecionado", "Mês anterior"]}
      labels={days.map((d) => d.day.slice(8))}
      hours={days.map((d, i) => ({
        hour: i,
        net: d.net_sales,
        previous_net: d.prev_net_sales,
        in_progress: false,
      }))}
    />
  );
}
function SalesComparisonChart({
  hours,
  theme,
  label,
  labels,
  names,
}: {
  hours: ComparisonHour[];
  theme: Props["theme"];
  label: string;
  labels: string[];
  names: [string, string];
}) {
  return (
    <Chart
      label={label}
      option={{
        ...base(theme),
        grid: { top: 50, right: 20, bottom: 30, left: 70 },
        legend: {
          data: names,
          top: 0,
          left: 0,
          textStyle: { color: theme === "dark" ? "#a3a3a3" : "#737373" },
        },
        tooltip: {
          trigger: "axis",
          valueFormatter: (v) =>
            typeof v === "number" ? format(v, true) : "Indisponível",
        },
        xAxis: {
          type: "category",
          data: labels,
          axisLabel: { color: theme === "dark" ? "#a3a3a3" : "#737373" },
        },
        yAxis: {
          type: "value",
          axisLabel: {
            color: theme === "dark" ? "#a3a3a3" : "#737373",
            formatter: (v: number) => format(v, true),
          },
          splitLine: {
            lineStyle: { color: theme === "dark" ? "#333333" : "#f0f0f0" },
          },
        },
        series: [
          {
            name: names[0],
            type: "bar",
            barMaxWidth: 38,
            itemStyle: { color: "#066fd1", borderRadius: [2, 2, 0, 0] },
            data: hours.map((h) => (h.net === null ? null : Number(h.net))),
          },
          {
            name: names[1],
            type: "line",
            connectNulls: false,
            symbol: "none",
            lineStyle: { type: "dashed", color: "#737373" },
            itemStyle: { color: "#737373" },
            data: hours.map((h) =>
              h.previous_net === null ? null : Number(h.previous_net),
            ),
          },
        ],
      }}
    />
  );
}

export function Donut({
  data,
  label,
  currency = true,
  theme,
  formattedValues,
}: Props) {
  if (data.length > 6) throw new Error("Donut supports at most six groups.");
  return (
    <Chart
      label={label}
      option={{
        ...base(theme),
        tooltip: {
          trigger: "item",
          valueFormatter: (v, index) =>
            formattedValues?.[index] ??
            (typeof v === "number" ? format(v, currency) : "Sem base"),
        },
        legend: {
          orient: "vertical",
          right: "5%",
          top: "middle",
          textStyle: { color: theme === "dark" ? "#e5e5e5" : "#404040" },
        },
        series: [
          {
            type: "pie",
            radius: ["48%", "74%"],
            center: ["30%", "50%"],
            label: { show: false },
            data: data.map((p) => ({ name: p.label, value: p.value ?? 0 })),
          },
        ],
        media: [
          {
            query: { maxWidth: 400 },
            option: {
              legend: {
                orient: "horizontal",
                left: "center",
                right: "auto",
                top: "auto",
                bottom: 0,
              },
              series: [{ center: ["50%", "40%"], radius: ["40%", "65%"] }],
            },
          },
        ],
      }}
    />
  );
}
