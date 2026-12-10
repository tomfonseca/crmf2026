import type { TodayReport, TodayStore } from "../apps/dash/src/today-client";
import { dashStores } from "./dash-fixtures";

export function todayReport(store?: string, populated = true): TodayReport {
  const stores: TodayStore[] = dashStores.map((id, i) => ({
    id,
    name: `Loja sintética ${i + 1}`,
    timezone: "America/Sao_Paulo",
    today: "2026-12-10",
    previous: "2026-12-03",
    previous_coverage: populated ? "complete" : "none",
    as_of: "2026-12-10T16:30:00Z",
    kpis: {
      net: populated ? "25.0000" : null,
      coupons: populated ? "2" : null,
      ticket: populated ? "12.5000" : null,
      last_sale_at: populated ? "2026-12-10T16:20:00Z" : null,
      previous_net: populated ? "20.0000" : null,
      previous_coupons: populated ? "2" : null,
      previous_ticket: populated ? "10.0000" : null,
      net_change: populated ? "25.0000" : null,
      coupons_change: populated ? "0.0000" : null,
      ticket_change: populated ? "25.0000" : null,
    },
    hours: Array.from({ length: 16 }, (_, h) => ({
      hour: h + 7,
      net:
        populated && h === 6
          ? "25.0000"
          : populated && h === 1
            ? "0.0000"
            : null,
      previous_net: populated ? (h === 6 ? "20.0000" : "0.0000") : null,
      in_progress: h === 6,
    })),
    freshness: {
      state: populated ? "ok" : "no_data",
      last_received_at: populated ? "2026-12-10T16:28:00Z" : null,
      data_as_of: populated ? "2026-12-10T16:29:00Z" : null,
      age_seconds: populated ? 120 : null,
      stale_after_seconds: 1800,
    },
    outside_window_net: null,
  }));
  if (store)
    return { realtime: false, stores: stores.filter((s) => s.id === store) };
  return {
    realtime: false,
    stores,
    network: {
      stores_total: stores.length,
      stores_with_data: populated ? stores.length : 0,
      stores_stale: 0,
      kpis: {
        ...stores[0].kpis,
        net: populated ? "50.0000" : null,
        coupons: populated ? "4" : null,
        previous_net: populated ? "40.0000" : null,
        previous_coupons: populated ? "4" : null,
      },
      hours: stores[0].hours.map((h) => ({
        ...h,
        net: h.net === null ? null : h.net === "0.0000" ? "0.0000" : "50.0000",
        previous_net: h.previous_net === "20.0000" ? "40.0000" : h.previous_net,
      })),
      ...(populated
        ? {
            last_sale: {
              at: "2026-12-10T16:20:00Z",
              store_id: stores[0].id,
              store_name: stores[0].name,
            },
          }
        : {}),
    },
  };
}
