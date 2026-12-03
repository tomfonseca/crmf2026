import { createAppClient, type AppComponents } from "@crmf/api-client";
import { AuthFailure } from "@crmf/auth";

type Schema = AppComponents["schemas"];
export type FirstAdminState = Schema["FirstAdminState"];
export type FirstAdminInput = Schema["FirstAdminInput"];
export type FirstAdminReceipt = Schema["FirstAdminReceipt"];
export interface FirstAdminClient {
  state(id: string, signal?: AbortSignal): Promise<FirstAdminState>;
  issue(
    id: string,
    input: FirstAdminInput,
    signal?: AbortSignal,
  ): Promise<FirstAdminReceipt>;
}
export function createFirstAdminClient(
  api: ReturnType<typeof createAppClient>,
): FirstAdminClient {
  const options = (signal?: AbortSignal) => ({
    credentials: "include" as const,
    cache: "no-store" as const,
    signal: signal
      ? AbortSignal.any([signal, AbortSignal.timeout(12000)])
      : AbortSignal.timeout(12000),
  });
  async function guarded<T>(action: () => Promise<T>): Promise<T> {
    try {
      return await action();
    } catch (error) {
      if (error instanceof AuthFailure) throw error;
      throw new AuthFailure(0);
    }
  }
  function idChecked(id: string) {
    if (
      !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(
        id,
      ) ||
      /^0{8}-0{4}-0{4}-0{4}-0{12}$/.test(id)
    )
      throw new AuthFailure(400);
  }
  return {
    state: (id, signal) =>
      guarded(async () => {
        idChecked(id);
        const r = await api.GET("/v1/hq/tenants/{id}/first-admin", {
          ...options(signal),
          params: { path: { id } },
        });
        if (r.response.status !== 200)
          throw new AuthFailure(r.response.status, r.error?.type);
        const data = r.data;
        if (
          !data ||
          Object.keys(data).length !== 2 ||
          !["not_issued", "pending", "accepted"].includes(data.state) ||
          !Number.isInteger(data.revision) ||
          data.revision < 0 ||
          data.revision > 2147483647 ||
          (data.state === "not_issued") !== (data.revision === 0)
        )
          throw new AuthFailure(502);
        return data;
      }),
    issue: (id, input, signal) =>
      guarded(async () => {
        idChecked(id);
        const r = await api.POST("/v1/hq/tenants/{id}/first-admin", {
          ...options(signal),
          params: { path: { id }, header: { "X-CRMF-Request": "1" } },
          body: input,
        });
        if (r.response.status !== 201)
          throw new AuthFailure(r.response.status, r.error?.type);
        const data = r.data;
        if (
          !data ||
          Object.keys(data).length !== 3 ||
          !/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(data.token) ||
          data.revision !== input.expected_revision + 1 ||
          !Number.isFinite(Date.parse(data.expires_at)) ||
          Date.parse(data.expires_at) <= Date.now() ||
          Date.parse(data.expires_at) > Date.now() + 72 * 3600000 + 60000
        )
          throw new AuthFailure(502);
        return data;
      }),
  };
}

export function firstAdminDestination(
  value: string,
  development = false,
): string | null {
  try {
    const url = new URL(value);
    const local = ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname);
    if (
      url.username ||
      url.password ||
      url.search ||
      url.hash ||
      url.pathname !== "/" ||
      (url.protocol !== "https:" &&
        !(development && local && url.protocol === "http:"))
    )
      return null;
    return url.origin + "/login/convite";
  } catch {
    return null;
  }
}
