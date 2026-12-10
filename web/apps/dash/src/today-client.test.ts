import { afterEach, describe, expect, it, vi } from "vitest";
import { createTodayClient, type TodayReport } from "./today-client";
import { dashIdentity, dashStores } from "../../../test/dash-fixtures";
import { todayReport } from "../../../test/today-fixtures";

const client = () => createTodayClient("http://localhost:8080", true);
const signal = () => new AbortController().signal;
function respond(body: unknown, status = 200) {
  const fetch = vi.fn().mockResolvedValue(
    new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
afterEach(() => vi.unstubAllGlobals());
describe("Today API boundary", () => {
  it("uses the generated route, secure session, no-store and exact decimal strings", async () => {
    const body = todayReport(dashStores[0]);
    body.stores[0].kpis.net = "9999999999.9999";
    const fetch = respond(body);
    const result = await client().read(dashIdentity, dashStores[0], signal());
    expect(result.stores[0].kpis.net).toBe("9999999999.9999");
    const request: Request = fetch.mock.calls[0][0];
    expect(request.url).toBe(
      `http://localhost:8080/v1/dash/today?store=${dashStores[0]}`,
    );
    expect(request.credentials).toBe("include");
    expect(request.cache).toBe("no-store");
    expect(request.headers.has("Authorization")).toBe(false);
  });
  it("accepts missing data and real zero without converting one into the other", async () => {
    respond(todayReport(undefined, false));
    expect(
      (await client().read(dashIdentity, undefined, signal())).network?.kpis
        .net,
    ).toBeNull();
    respond(todayReport());
    expect(
      (await client().read(dashIdentity, undefined, signal())).stores[0]
        .hours[1].net,
    ).toBe("0.0000");
  });
  it.each([401, 402, 403, 404, 503])(
    "preserves HTTP %s and the module error",
    async (status) => {
      respond({ type: "module_not_in_plan" }, status);
      await expect(
        client().read(dashIdentity, undefined, signal()),
      ).rejects.toMatchObject({ status, kind: "module_not_in_plan" });
    },
  );
  it("rejects malformed or ungranted filters without a request", async () => {
    const fetch = respond(todayReport());
    for (const id of ["invalid", "99999999-9999-4999-8999-999999999999"])
      await expect(
        client().read(dashIdentity, id, signal()),
      ).rejects.toMatchObject({ status: 404 });
    expect(fetch).not.toHaveBeenCalled();
  });
  it("rejects invalid payloads, duplicate stores, missing network and mismatched filters", async () => {
    const mutations: ((v: TodayReport) => void)[] = [
      (v) => {
        v.stores[0].kpis.net = "NaN";
      },
      (v) => {
        v.stores[0].hours.pop();
      },
      (v) => {
        v.stores[0].timezone = "Local";
      },
      (v) => {
        v.stores[0].today = "2026-02-30";
      },
      (v) => {
        v.stores[0].freshness.age_seconds = -1;
      },
      (v) => {
        v.stores[1].id = v.stores[0].id;
      },
      (v) => {
        delete v.network;
      },
    ];
    for (const mutate of mutations) {
      const body = todayReport();
      mutate(body);
      respond(body);
      await expect(
        client().read(dashIdentity, undefined, signal()),
      ).rejects.toMatchObject({ status: 502 });
    }
    respond(todayReport(dashStores[1]));
    await expect(
      client().read(dashIdentity, dashStores[0], signal()),
    ).rejects.toMatchObject({ status: 502 });
  });
  it("treats a newly unauthorized response as expired access", async () => {
    const body = todayReport();
    body.stores[0].id = "99999999-9999-4999-8999-999999999999";
    if (body.network?.last_sale)
      body.network.last_sale.store_id = body.stores[0].id;
    respond(body);
    await expect(
      client().read(dashIdentity, undefined, signal()),
    ).rejects.toMatchObject({ status: 401 });
  });
  it("passes cancellation to fetch and never falls back to demonstration data", async () => {
    const abort = new AbortController();
    abort.abort();
    const fetch = vi.fn(async (request: Request) => {
      expect(request.signal.aborted).toBe(true);
      throw new DOMException("Aborted", "AbortError");
    });
    vi.stubGlobal("fetch", fetch);
    await expect(
      client().read(dashIdentity, undefined, abort.signal),
    ).rejects.toMatchObject({ status: 0 });
  });
});
