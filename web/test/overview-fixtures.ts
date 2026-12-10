import type { Identity } from "../packages/auth/src/client";
import type {
  OverviewReport,
  OverviewMetrics,
} from "../apps/dash/src/overview-client";
import { dashIdentity, dashStores } from "./dash-fixtures";
export const overviewIdentity: Identity = {
  ...dashIdentity,
  grants: [{ role: "network_admin" }],
};
export function overviewReport(
  from = "2026-11-01",
  to = "2026-11-30",
  ids: string[] = [],
  populated = true,
): OverviewReport {
  const selected = dashStores.filter((id) => !ids.length || ids.includes(id));
  const metric = (net: string): OverviewMetrics => ({
    net_sales: populated ? net : null,
    coupons: populated ? "2.0000" : null,
    ticket: populated ? "12.5000" : null,
    items_per_coupon: populated ? "3.0000" : null,
  });
  const stores = selected.map((id) => ({
    id,
    name: `Loja sintética ${dashStores.indexOf(id) + 1}`,
    locality: null,
    timezone: "America/Sao_Paulo",
    today: "2026-11-25",
    from,
    to: to > "2026-11-25" ? "2026-11-25" : to,
    ...metric("25.0000"),
    prev: null,
    changes: null,
    sync_state: "ok" as const,
    coverage: populated ? ("partial" as const) : ("none" as const),
    margin: null,
  }));
  const days = Math.round((Date.parse(to) - Date.parse(from)) / 86400000) + 1;
  const daily = Array.from({ length: days }, (_, i) => ({
    day: from.slice(0, 8) + String(i + 1).padStart(2, "0"),
    net_sales:
      populated && i === 0
        ? selected.length === 2
          ? "50.0000"
          : "25.0000"
        : populated && i === 1
          ? "0.0000"
          : null,
    prev_net_sales: null,
    coverage: populated && i < 2 ? ("complete" as const) : ("none" as const),
    stores_with_data: populated && i < 2 ? selected.length : 0,
  }));
  return {
    from,
    to,
    history_from: "2025-12-01",
    as_of: "2026-11-25T16:30:00Z",
    data_through: populated ? "2026-11-25T16:28:00Z" : null,
    stores_total: stores.length,
    stores_ok: stores.length,
    stores_with_data: populated ? stores.length : 0,
    coverage: populated ? "partial" : "none",
    totals: {
      ...metric(selected.length === 2 ? "50.0000" : "25.0000"),
      coupons: populated ? (selected.length === 2 ? "4.0000" : "2.0000") : null,
      prev: null,
    },
    changes: null,
    daily,
    stores,
    store_options: dashStores.map((id, i) => ({
      id,
      name: `Loja sintética ${i + 1}`,
      timezone: "America/Sao_Paulo",
      today: "2026-11-25",
    })),
    complete_days: populated ? 2 : 0,
    best_day: populated ? daily[0] : null,
    average_day: populated
      ? selected.length === 2
        ? "25.0000"
        : "12.5000"
      : null,
    categories: null,
    margin: null,
    cmv: null,
    actions: null,
  };
}
