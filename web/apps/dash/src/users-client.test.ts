import { afterEach, expect, it, vi } from "vitest";
import { createUsersClient, type UserPage } from "./users-client";
import { dashIdentity } from "../../../test/dash-fixtures";

const admin = { ...dashIdentity, grants: [{ role: "network_admin" }] };
const user = {
  id: "10000000-0000-4000-8000-000000000001",
  name: "Pessoa sintética",
  email: "pessoa@example.invalid",
  status: "active",
  created_at: "2026-01-01T00:00:00Z",
  grants: [{ role: "network_admin" }],
};
afterEach(() => vi.unstubAllGlobals());
it("reads a secret-free page with tenant cookie and no tenant selector or browser cache", async () => {
  const fetch = vi
    .fn()
    .mockResolvedValue(
      new Response(JSON.stringify({ items: [user] }), { status: 200 }),
    );
  vi.stubGlobal("fetch", fetch);
  const result = await createUsersClient("http://localhost:8080", true).list(
    admin,
    "",
    new AbortController().signal,
  );
  expect(result.items[0].name).toBe("Pessoa sintética");
  const request: Request = fetch.mock.calls[0][0];
  expect(request.url).toBe("http://localhost:8080/v1/users");
  expect(request.credentials).toBe("include");
  expect(request.cache).toBe("no-store");
  expect(request.headers.has("Authorization")).toBe(false);
});
it("rejects unauthorized scopes and noncanonical cursors before network I/O", async () => {
  const fetch = vi.fn();
  vi.stubGlobal("fetch", fetch);
  const c = createUsersClient("https://api.example.invalid");
  const signal = new AbortController().signal;
  for (const s of [
    dashIdentity,
    { ...admin, realm: "platform" as const },
    { ...admin, tenant_id: undefined },
    {
      ...admin,
      grants: [{ role: "network_admin", store_id: dashIdentity.store_ids[0] }],
    },
  ])
    await expect(c.list(s, "", signal)).rejects.toMatchObject({ status: 403 });
  for (const after of [
    "bad",
    "00000000-0000-0000-0000-000000000000",
    user.id.toUpperCase(),
    user.id + "&tenant_id=other",
  ]) {
    if (after === user.id) continue;
    await expect(c.list(admin, after, signal)).rejects.toMatchObject({
      status: 400,
    });
  }
  expect(fetch).not.toHaveBeenCalled();
});
it("validates a complete bounded page and sends only its canonical cursor", async () => {
  const items: UserPage["items"] = Array.from({ length: 100 }, (_, i) => ({
    ...user,
    id: `10000000-0000-4000-8000-${String(i + 1).padStart(12, "0")}`,
    status: "active",
    grants: [{ role: "network_admin" }],
  }));
  const cursor = items[99].id;
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(
      new Response(JSON.stringify({ items, next_cursor: cursor })),
    )
    .mockResolvedValueOnce(new Response(JSON.stringify({ items: [] })));
  vi.stubGlobal("fetch", fetch);
  const c = createUsersClient("https://api.example.invalid");
  expect(
    (await c.list(admin, "", new AbortController().signal)).next_cursor,
  ).toBe(cursor);
  await c.list(admin, cursor, new AbortController().signal);
  expect((fetch.mock.calls[1][0] as Request).url).toBe(
    `https://api.example.invalid/v1/users?after=${cursor}`,
  );
});
it("rejects duplicates, order drift, unknown secrets, roles, foreign-shaped grants and invalid cursors as incompatible, not partial lists", async () => {
  const bodies: unknown[] = [
    { items: [user, user] },
    { items: [user], next_cursor: user.id },
    { items: [{ ...user, password_hash: "never render" }] },
    { items: [{ ...user, status: "unknown" }] },
    { items: [{ ...user, grants: [{ role: "platform_admin" }] }] },
    { items: [{ ...user, grants: [{ role: "employee" }] }] },
    {
      items: [
        {
          ...user,
          grants: [
            { role: "network_admin", store_id: dashIdentity.store_ids[0] },
          ],
        },
      ],
    },
    { items: Array(101).fill(user) },
    { items: [{ ...user, created_at: "bad" }] },
    {
      items: [
        { ...user, grants: [{ role: "network_admin", token: "secret" }] },
      ],
    },
    { items: [user], token: "secret" },
  ];
  for (const body of bodies) {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response(JSON.stringify(body))),
    );
    await expect(
      createUsersClient("https://api.example.invalid").list(
        admin,
        "",
        new AbortController().signal,
      ),
    ).rejects.toMatchObject({ status: 502 });
  }
});
it("preserves unavailable and forbidden responses instead of successful empty pages", async () => {
  for (const status of [401, 402, 403, 404, 429, 503]) {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            status,
            type: "denied",
            title: "private diagnostic",
          }),
          { status },
        ),
      ),
    );
    await expect(
      createUsersClient("https://api.example.invalid").list(
        admin,
        "",
        new AbortController().signal,
      ),
    ).rejects.toMatchObject({ status });
  }
});
