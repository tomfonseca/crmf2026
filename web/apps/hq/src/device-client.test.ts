import { afterEach, expect, test, vi } from "vitest";
import { createDeviceClient } from "./device-client";
const id = "00000000-0000-7000-8000-000000000001",
  key = "00000000-0000-7000-8000-000000000002";
const d = {
  id: key,
  store_id: id,
  status: "active",
  paired_at: "2026-11-27T12:00:00Z",
};
afterEach(() => vi.unstubAllGlobals());
test("device setup is explicitly enabled without changing the published read-only default", () => {
  expect(
    createDeviceClient("https://api.example.invalid", false, false).setup,
  ).toBeUndefined();
  expect(
    createDeviceClient("https://api.example.invalid", false, true).setup,
  ).toBeDefined();
});
test("device client rejects secrets, foreign bindings, bad cursors and false absence", async () => {
  for (const body of [
    { items: [{ ...d, public_key: "not permitted" }] },
    { items: [{ ...d, store_id: key }] },
    { items: [d, d] },
    { items: null },
    { items: [], next_cursor: key },
    { items: [{ ...d, status: "collecting" }] },
    { items: [{ ...d, revoked_at: "2026-11-27T13:00:00Z" }] },
  ]) {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
    await expect(
      createDeviceClient("https://api.example.invalid").list(
        id,
        "",
        new AbortController().signal,
      ),
    ).rejects.toMatchObject({ status: 502 });
  }
});
test("device requests are cookie-only, no-store, no retry, exact body-free revocation", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(
      new Response('{"items":[]}', {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    )
    .mockResolvedValueOnce(new Response(null, { status: 204 }))
    .mockResolvedValueOnce(new Response(null, { status: 503 }));
  vi.stubGlobal("fetch", fetch);
  const c = createDeviceClient("https://api.example.invalid"),
    signal = new AbortController().signal;
  expect(await c.list(id, "", signal)).toEqual({ items: [] });
  await c.revoke(id, key, signal);
  const req = fetch.mock.calls[1][0] as Request;
  expect(req.url).toBe(
    `https://api.example.invalid/v1/hq/stores/${id}/devices/${key}`,
  );
  expect(req.method).toBe("DELETE");
  expect(req.credentials).toBe("include");
  expect(req.cache).toBe("no-store");
  expect(req.headers.get("X-CRMF-Request")).toBe("1");
  expect(req.headers.has("Authorization")).toBe(false);
  expect(await req.text()).toBe("");
  await expect(c.revoke(id, key, signal)).rejects.toMatchObject({
    status: 503,
  });
  expect(fetch).toHaveBeenCalledTimes(3);
});
