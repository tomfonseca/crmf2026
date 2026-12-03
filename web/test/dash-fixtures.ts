import type { DashMetrics, DashReport } from "../apps/dash/src/live-client";
export const dashUser = "11111111-1111-4111-8111-111111111111";
export const dashTenant = "22222222-2222-4222-8222-222222222222";
export const dashStores = [
  "33333333-3333-4333-8333-333333333333",
  "44444444-4444-4444-8444-444444444444",
];
export const dashIdentity = {
  user_id: dashUser,
  realm: "tenant" as const,
  tenant_id: dashTenant,
  store_ids: dashStores,
  grants: dashStores.map((store_id) => ({
    role: "employee",
    store_id,
    seller_code: "synthetic",
  })),
};
export function emptyMetrics(): DashMetrics {
  return {
    status: "not_received",
    net: null,
    store_net: null,
    store_coupons: null,
    store_ticket: null,
    coupon_share: null,
    coupons: null,
    quantity: null,
    ticket: null,
    units_per_coupon: null,
    share: null,
    cmv: null,
    target: null,
    attainment: null,
    remaining: null,
    data_as_of: null,
  };
}
export function dashReport(
  from: string,
  to: string,
  store?: string,
  populated = false,
): DashReport {
  const today = new Date().toISOString().slice(0, 10),
    stamp = new Date(Date.now() - 60000).toISOString();
  const options = dashStores.map((id, i) => ({
    id,
    name: `Loja sintética ${i + 1}`,
    timezone: "UTC",
    today,
  }));
  const selected = options.filter((s) => !store || s.id === store);
  const first = selected[0];
  const metrics: DashMetrics =
    populated && first
      ? {
          ...emptyMetrics(),
          status: "partial",
          net: "7.0000",
          store_net: "14.0000",
          coupons: "2.0000",
          store_coupons: "4.0000",
          store_ticket: "3.5000",
          coupon_share: "50.0000",
          quantity: "7.0000",
          ticket: "3.5000",
          units_per_coupon: "3.5000",
          share: "50.0000",
          data_as_of: stamp,
        }
      : emptyMetrics();
  const series: DashReport["series"] = [];
  for (
    let month = new Date(from.slice(0, 7) + "-01T00:00:00Z");
    month.toISOString().slice(0, 10) <= to;
    month = new Date(
      Date.UTC(month.getUTCFullYear(), month.getUTCMonth() + 1, 1),
    )
  ) {
    series.push({
      ...emptyMetrics(),
      ...(populated && series.length === 0 ? metrics : {}),
      month: month.toISOString().slice(0, 7),
    });
  }
  return {
    user_id: dashUser,
    from,
    to,
    export_allowed: true,
    projection_status: "unvalidated",
    store_options: options,
    metrics,
    series,
    stores: selected.map((s, i) => ({
      ...s,
      from,
      to: to < today ? to : today,
      seller_linked: true,
      status: populated && i === 0 ? "partial" : "not_received",
      sales_state: populated && i === 0 ? "processed" : "not_received",
      sales_validation: populated && i === 0 ? "complete" : "unvalidated",
      groups: [],
      targets: [],
      group_targets: [],
      days:
        populated && i === 0
          ? [
              {
                date: from,
                coverage: "complete",
                coverage_from: from + "T00:00:00Z",
                coverage_until: new Date(
                  Date.parse(from) + 86400000,
                ).toISOString(),
                data_as_of: stamp,
                net: "7.0000",
                store_net: "14.0000",
                store_coupons: "4",
                coupons: "2",
                quantity: "7.0000",
                cost: null,
              },
            ]
          : [],
    })),
    goals:
      populated && first
        ? Array.from({ length: 7 }, (_, i) => ({
            store_id: first.id,
            store_name: first.name,
            group_key: `g${i}`,
            label: i === 0 ? "=1+1" : `Grupo sintético ${i + 1}`,
            status: "partial",
            net: "1.0000",
            quantity: "1.0000",
            target: null,
            attainment: null,
            remaining: null,
            share: "14.2857",
          }))
        : [],
  };
}
