import { afterEach, expect, test, vi } from "vitest";
import { checkedFreshness, createBatchClient } from "./batches-client";
afterEach(() => vi.unstubAllGlobals());
const id = "00000000-0000-7000-8000-000000000001";
const fresh = {
  store_id: id,
  tenant_id: id,
  store_code: "S1",
  store_name: "Loja",
  interval_seconds: 60,
  last_sent_at: "2026-12-03T12:00:00Z",
  last_event_at: "2026-12-03T12:00:01Z",
  last_error_code: "future_code",
};
const respond = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
test.each([
  { ...fresh, store_id: "x" },
  { ...fresh, tenant_id: "x" },
  { ...fresh, interval_seconds: -1 },
  { ...fresh, interval_seconds: 1.5 },
  { ...fresh, last_sent_at: null },
  { ...fresh, last_event_at: "x" },
  { ...fresh, last_error_code: "PRIVATE ERROR" },
  { ...fresh, secret: "x" },
])("freshness fails closed on malformed metadata", (value) => {
  expect(() => checkedFreshness(value as never)).toThrow();
});
test("freshness accepts missing events and unknown codes", () => {
  expect(checkedFreshness(fresh)).toBe(fresh);
  expect(
    checkedFreshness({
      store_id: id,
      tenant_id: id,
      store_code: "S1",
      store_name: "Loja",
      interval_seconds: 0,
    }),
  ).toBeTruthy();
});
test("freshness uses authenticated GET with tenant filter and validates response", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValue(respond({ items: [fresh], truncated: false }));
  vi.stubGlobal("fetch", fetch);
  const client = createBatchClient("https://api.example.invalid");
  expect(
    (await client.freshness(id, new AbortController().signal)).items,
  ).toEqual([fresh]);
  const req = fetch.mock.calls[0][0] as Request;
  expect(req.method).toBe("GET");
  expect(req.credentials).toBe("include");
  expect(req.cache).toBe("no-store");
  expect(new URL(req.url).searchParams.get("tenant_id")).toBe(id);
  for (const body of [
    { items: Array(101).fill(fresh), truncated: false },
    { items: [fresh], truncated: "false" },
    { items: [fresh], truncated: false, rows: [] },
    {
      items: [{ ...fresh, tenant_id: "00000000-0000-7000-8000-000000000002" }],
      truncated: false,
    },
  ]) {
    fetch.mockResolvedValueOnce(respond(body));
    await expect(
      client.freshness(id, new AbortController().signal),
    ).rejects.toMatchObject({ status: 502 });
  }
  fetch.mockResolvedValueOnce(respond({}, 403));
  await expect(
    client.freshness(id, new AbortController().signal),
  ).rejects.toMatchObject({ status: 403 });
});
