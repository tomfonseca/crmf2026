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
