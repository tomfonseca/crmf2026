import { afterEach, expect, test, vi } from "vitest";
import { createDeviceSetupClient } from "./device-setup-client";
const store = "00000000-0000-7000-8000-000000000001",
  id = "00000000-0000-7000-8000-000000000002";
const device = {
  id,
  store_id: store,
  name: "Servidor sintético",
  status: "pending",
  created_at: "2026-11-29T12:00:00Z",
};
test("source-bound profiles are explicit, versioned and never inferred", async () => {
  const profile = {
    schema_version: 1,
    expected_device_id: id,
    expected_tenant_id: store,
    expected_store_id: store,
    device_name: "Synthetic device",
    store_name: "Synthetic store",
    network_name: "Synthetic network",
    origin: "https://api.synthetic.invalid",
    download_url: "https://setup.synthetic.invalid/setup.exe",
    timezone: "America/Sao_Paulo",
    erp: "linx_big",
    interval_seconds: 5400,
  };
  for (const value of [
    profile,
    { ...profile, schema_version: 2, source_store: 17 },
  ]) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => response(value)),
    );
    await expect(
      createDeviceSetupClient("https://api.synthetic.invalid").profile(
        store,
        id,
        new AbortController().signal,
      ),
    ).resolves.toEqual(value);
  }
  for (const value of [
    { ...profile, source_store: 17 },
    { ...profile, schema_version: 2 },
    ...[0, -1, null, "17", 1.5, 2147483648].map((source_store) => ({
      ...profile,
      schema_version: 2,
      source_store,
    })),
  ]) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => response(value)),
    );
    await expect(
      createDeviceSetupClient("https://api.synthetic.invalid").profile(
        store,
        id,
        new AbortController().signal,
      ),
    ).rejects.toMatchObject({ status: 502 });
  }
});
test("manual profiles omit distribution but never accept an invalid supplied URL", async () => {
  const profile = {
    schema_version: 2,
    source_store: 17,
    expected_device_id: id,
    expected_tenant_id: store,
    expected_store_id: store,
    device_name: "Synthetic device",
    store_name: "Synthetic store",
    network_name: "Synthetic network",
    origin: "https://api.synthetic.invalid",
    timezone: "America/Sao_Paulo",
    erp: "linx_big",
    interval_seconds: 5400,
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => response(profile)),
  );
  await expect(
    createDeviceSetupClient("https://api.synthetic.invalid").profile(
      store,
      id,
      new AbortController().signal,
    ),
  ).resolves.toEqual(profile);
  for (const download_url of [
    "",
    null,
    "http://untrusted.invalid",
    "https://setup.invalid/setup.exe?secret=never",
  ]) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => response({ ...profile, download_url })),
    );
    await expect(
      createDeviceSetupClient("https://api.synthetic.invalid").profile(
        store,
        id,
        new AbortController().signal,
      ),
    ).rejects.toMatchObject({ status: 502 });
  }
});
afterEach(() => vi.unstubAllGlobals());
function response(data: unknown) {
  return new Response(JSON.stringify(data), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}
test("enrollment consultation rejects leaked credentials, foreign identities and fabricated hardware", async () => {
  for (const bad of [
    { ...device, public_key: "never" },
    { ...device, code: "NEVER123" },
    { ...device, store_id: id },
    { ...device, last_contact_at: "not confirmed" },
    {
      ...device,
      inventory: {
        schema_version: 1,
        os: null,
        processor: null,
        memory_bytes: 0,
        volumes: null,
      },
    },
    {
      ...device,
      inventory: {
        schema_version: 1,
        os: null,
        processor: null,
        memory_bytes: null,
        volumes: [
          { unit: "C:", total_bytes: 100, used_bytes: 1, free_bytes: 100 },
        ],
      },
    },
  ]) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => response({ items: [bad], email_available: false })),
    );
    await expect(
      createDeviceSetupClient("https://api.synthetic.invalid").list(
        store,
        "",
        new AbortController().signal,
      ),
    ).rejects.toMatchObject({ status: 502 });
  }
});
test("only the selected store is queried, cookie-only and no-store", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValue(response({ items: [device], email_available: false }));
  vi.stubGlobal("fetch", fetch);
  const page = await createDeviceSetupClient(
    "https://api.synthetic.invalid",
  ).list(store, "", new AbortController().signal);
  expect(page.items[0].id).toBe(id);
  expect(fetch).toHaveBeenCalledTimes(1);
  const request = fetch.mock.calls[0]?.[0];
  expect(request).toMatchObject({
    credentials: "include",
    cache: "no-store",
    method: "GET",
  });
});
