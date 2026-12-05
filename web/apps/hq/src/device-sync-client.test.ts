import { afterEach, expect, test, vi } from "vitest";
import { createDeviceSyncClient } from "./device-sync-client";
import {
  developmentStore,
  developmentDevice,
  developmentOverview,
  developmentSync,
} from "./device-development";
afterEach(() => vi.unstubAllGlobals());
const signal = () => new AbortController().signal;
function reply(value: unknown, status = 200) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
test("uses the typed summary endpoint, bounded filters and session without retries", async () => {
  const fetch = vi.fn(async () => reply(developmentOverview()));
  vi.stubGlobal("fetch", fetch);
  await createDeviceSyncClient("https://api.invalid").overview(
    {
      tenant_id: developmentStore.tenant_id,
      q: "loja",
      status: "attention",
      cursor: "",
    },
    signal(),
  );
  const req = fetch.mock.calls[0] as unknown as [Request];
  expect(req[0].url).toContain("/v1/hq/devices/overview?tenant_id=");
  expect(req[0].credentials).toBe("include");
  expect(req[0].cache).toBe("no-store");
  expect(fetch).toHaveBeenCalledTimes(1);
});
test("never substitutes development data for failed production reads", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => reply({}, 503)),
  );
  await expect(
    createDeviceSyncClient("https://api.invalid").sync(
      developmentStore.id,
      developmentDevice.id,
      signal(),
    ),
  ).rejects.toMatchObject({ status: 503 });
});
test("batch detail is scoped to store/device and rejects a different batch", async () => {
  const id = developmentStore.id;
  const at = "2026-12-01T12:00:00Z";
  const data = {
    id,
    created_at: at,
    rows: 0,
    window_from: "",
    window_to: "",
    status: "reserved",
    events: [],
    events_truncated: false,
  };
  const fetch = vi.fn(async (_req: Request) => reply(data));
  vi.stubGlobal("fetch", fetch);
  const client = createDeviceSyncClient("https://api.invalid");
  await client.batch(id, developmentDevice.id, id, signal());
  const req = fetch.mock.calls[0][0];
  expect(req.url).toBe(
    `https://api.invalid/v1/hq/stores/${id}/devices/${developmentDevice.id}/batches/${id}`,
  );
  expect(req.credentials).toBe("include");
  expect(req.cache).toBe("no-store");
  expect(req.signal).toBeDefined();
  fetch.mockResolvedValue(reply({ ...data, id: developmentDevice.id }));
  await expect(
    client.batch(id, developmentDevice.id, id, signal()),
  ).rejects.toMatchObject({ status: 502 });
});
test.each([401, 403, 404, 503])(
  "batch detail preserves HTTP %i without fallback",
  async (status) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => reply({}, status)),
    );
    await expect(
      createDeviceSyncClient("https://api.invalid").batch(
        developmentStore.id,
        developmentDevice.id,
        developmentStore.id,
        signal(),
      ),
    ).rejects.toMatchObject({ status });
  },
);
test("rejects invalid batch identifiers before a request", async () => {
  const fetch = vi.fn();
  vi.stubGlobal("fetch", fetch);
  await expect(
    createDeviceSyncClient("https://api.invalid").batch(
      developmentStore.id,
      developmentDevice.id,
      "../other",
      signal(),
    ),
  ).rejects.toMatchObject({ status: 400 });
  expect(fetch).not.toHaveBeenCalled();
});
test.each(["history", "initial", "delta"] as const)(
  "accepts central %s with old omitted receipt metadata",
  async (type) => {
    const id = developmentStore.id,
      at = "2026-12-01T12:00:00Z";
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        reply({
          id,
          type,
          created_at: at,
          window_from: "2026-08-03",
          window_to: "2026-08-03",
          rows: 12800,
          status: "rejected",
          reason: "day_still_hot",
          events_truncated: false,
          events: [
            {
              at,
              stage: "cold",
              outcome: "rejected",
              reason: "day_still_hot",
              ms: 0,
              scope: "generation",
            },
          ],
        }),
      ),
    );
    await expect(
      createDeviceSyncClient("https://api.invalid").batch(
        id,
        developmentDevice.id,
        id,
        signal(),
      ),
    ).resolves.toMatchObject({ type, status: "rejected" });
  },
);
test("accepts central missing days without inventing counts or requiring v5", async () => {
  const data = {
    ...developmentSync(),
    cycles: "appafr",
    cycle_log: undefined,
    failures: undefined,
    history_days: [{ day: "2026-08-03", result: "missing" }],
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => reply(data)),
  );
  await expect(
    createDeviceSyncClient("https://api.invalid").sync(
      developmentStore.id,
      developmentDevice.id,
      signal(),
    ),
  ).resolves.toMatchObject({
    cycles: "appafr",
    history_days: [{ result: "missing" }],
  });
});
test("rejects impossible cycle strips", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => reply({ ...developmentSync(), cycles: "x".repeat(41) })),
  );
  await expect(
    createDeviceSyncClient("https://api.invalid").sync(
      developmentStore.id,
      developmentDevice.id,
      signal(),
    ),
  ).rejects.toMatchObject({ status: 502 });
});
