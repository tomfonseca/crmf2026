import { afterEach, expect, it, vi } from "vitest";
import { createOverviewClient, type OverviewReport } from "./overview-client";
import {
  overviewIdentity,
  overviewReport,
} from "../../../test/overview-fixtures";
import { dashIdentity, dashStores } from "../../../test/dash-fixtures";
const client = () => createOverviewClient("http://localhost:8080", true);
const read = (stores: string[] = []) =>
  client().read(
    overviewIdentity,
    "2026-11-01",
    "2026-11-30",
    stores,
    new AbortController().signal,
  );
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
it("uses generated route, session cookies, no-store and explicit monthly filters", async () => {
  const fetch = respond(overviewReport());
  const r = await read();
  expect(r.totals.net_sales).toBe("50.0000");
  const req: Request = fetch.mock.calls[0][0];
  expect(req.url).toBe(
    "http://localhost:8080/v1/dash/overview?from=2026-11-01&to=2026-11-30",
  );
  expect(req.credentials).toBe("include");
  expect(req.cache).toBe("no-store");
  expect(req.headers.has("Authorization")).toBe(false);
});
it("preserves missing data and true zero", async () => {
  respond(overviewReport(undefined, undefined, [], false));
  expect((await read()).totals.net_sales).toBeNull();
  respond(overviewReport());
  expect((await read()).daily[1].net_sales).toBe("0.0000");
});
it("rejects employee access, foreign and repeated filters before network", async () => {
  const fetch = respond(overviewReport());
  await expect(
    client().read(
      dashIdentity,
      "2026-11-01",
      "2026-11-30",
      [],
      new AbortController().signal,
    ),
  ).rejects.toMatchObject({ status: 403 });
  await expect(read(["bad"])).rejects.toMatchObject({ status: 404 });
  await expect(read([dashStores[0], dashStores[0]])).rejects.toMatchObject({
    status: 400,
  });
  expect(fetch).not.toHaveBeenCalled();
});
it("does not promote an employee grant to manager aggregate access", async () => {
  const scope = {
    ...overviewIdentity,
    grants: [
      { role: "store_manager", store_id: dashStores[0] },
      { role: "employee", store_id: dashStores[1], seller_code: "synthetic" },
    ],
  };
  const fetch = respond(overviewReport());
  await expect(
    client().read(
      scope,
      "2026-11-01",
      "2026-11-30",
      [dashStores[1]],
      new AbortController().signal,
    ),
  ).rejects.toMatchObject({ status: 404 });
  expect(fetch).not.toHaveBeenCalled();
  await expect(
    client().read(
      scope,
      "2026-11-01",
      "2026-11-30",
      [],
      new AbortController().signal,
    ),
  ).rejects.toMatchObject({ status: 401 });
  const body = overviewReport(undefined, undefined, [dashStores[0]]);
  body.store_options = body.store_options.filter((s) => s.id === dashStores[0]);
  respond(body);
  expect(
    (
      await client().read(
        scope,
        "2026-11-01",
        "2026-11-30",
        [],
        new AbortController().signal,
      )
    ).stores,
  ).toHaveLength(1);
});
it.each([401, 403, 404, 503])("preserves HTTP %s", async (status) => {
  respond({ type: "unavailable" }, status);
  await expect(read()).rejects.toMatchObject({ status });
});
it("rejects incompatible, incomplete, duplicated and ungranted payloads", async () => {
  const mutations: ((v: OverviewReport) => void)[] = [
    (v) => {
      v.totals.net_sales = "NaN";
    },
    (v) => {
      v.daily.pop();
    },
    (v) => {
      v.stores[0].id = dashStores[1];
    },
    (v) => {
      v.stores[0].id = "99999999-9999-4999-8999-999999999999";
    },
    (v) => {
      v.store_options[0].timezone = "Mars/Fake";
    },
    (v) => {
      Reflect.set(v.stores[0], "margin", "20.0000");
    },
    (v) => {
      v.from = "2026-10-01";
    },
  ];
  for (const mutate of mutations) {
    const body = overviewReport();
    mutate(body);
    respond(body);
    await expect(read()).rejects.toMatchObject({ status: expect.any(Number) });
  }
});
