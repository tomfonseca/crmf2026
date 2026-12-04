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
