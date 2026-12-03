import { afterEach, describe, expect, it, vi } from "vitest";
import { AuthFailure } from "@crmf/auth";
import { createDashClient } from "./live-client";
import { dashIdentity, dashReport } from "../../../test/dash-fixtures";

afterEach(() => vi.unstubAllGlobals());
const from = "2026-01-01",
  to = "2026-01-31";
describe("personal Dash client", () => {
  it("uses generated route, cookie, no-store and exact decimal strings", async () => {
    const body = dashReport(from, to, undefined, true);
    body.metrics.net = "9999999999.9999";
    const fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(body), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetch);
    const report = await createDashClient("http://localhost:8080", true).read(
      dashIdentity,
      from,
      to,
      undefined,
      new AbortController().signal,
    );
    expect(report.metrics.net).toBe("9999999999.9999");
    const request: Request = fetch.mock.calls[0][0];
    expect(request.url).toBe(
      `http://localhost:8080/v1/dash/report?from=${from}&to=${to}`,
    );
    expect(request.credentials).toBe("include");
    expect(request.cache).toBe("no-store");
    expect(request.headers.has("Authorization")).toBe(false);
  });
  it("rejects another identity or a newly unauthorized store before displaying data", async () => {
    for (const mutate of [
      (v: ReturnType<typeof dashReport>) => {
        v.user_id = "99999999-9999-4999-8999-999999999999";
      },
      (v: ReturnType<typeof dashReport>) => {
        v.store_options.push({
          ...v.store_options[0],
          id: "99999999-9999-4999-8999-999999999999",
        });
      },
    ]) {
      const body = dashReport(from, to);
      mutate(body);
      vi.stubGlobal(
        "fetch",
        vi
          .fn()
          .mockResolvedValue(
            new Response(JSON.stringify(body), { status: 200 }),
          ),
      );
      await expect(
        createDashClient("http://localhost:8080", true).read(
          dashIdentity,
          from,
          to,
          undefined,
          new AbortController().signal,
        ),
      ).rejects.toMatchObject({ status: 401 });
    }
  });
  it("never turns invalid numbers or unavailable storage into an empty success", async () => {
    for (const response of [
      new Response("{}", { status: 503 }),
      new Response(
        JSON.stringify({
          ...dashReport(from, to),
          metrics: { ...dashReport(from, to).metrics, net: "NaN" },
        }),
        { status: 200 },
      ),
    ]) {
      vi.stubGlobal("fetch", vi.fn().mockResolvedValue(response));
      await expect(
        createDashClient("http://localhost:8080", true).read(
          dashIdentity,
          from,
          to,
          undefined,
          new AbortController().signal,
        ),
      ).rejects.toBeInstanceOf(AuthFailure);
    }
  });
  it("keeps production endpoints canonical and HTTPS-only", () => {
    for (const base of [
      "http://localhost:8080",
      "https://api.example.invalid/path",
      "https://user:secret@api.example.invalid",
      "https://api.example.invalid/?q=1",
    ]) {
      expect(() => createDashClient(base)).toThrow();
    }
  });
});
