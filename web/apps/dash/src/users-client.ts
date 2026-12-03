import { createAppClient, type AppComponents } from "@crmf/api-client";
import { AuthFailure, createAuthClient, type Identity } from "@crmf/auth";

export type UserPage = AppComponents["schemas"]["NetworkUserPage"];
export interface UsersClient {
  list(scope: Identity, after: string, signal: AbortSignal): Promise<UserPage>;
}
const uuid = (v: unknown): v is string =>
  typeof v === "string" &&
  /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(v) &&
  v !== "00000000-0000-0000-0000-000000000000";
const record = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);
const keys = (v: Record<string, unknown>, allowed: string[]) =>
  Object.keys(v).every((k) => allowed.includes(k));
export function canReadUsers(scope: Identity) {
  return (
    scope.realm === "tenant" &&
    uuid(scope.tenant_id) &&
    scope.grants.some(
      (g) => g.role === "network_admin" && g.store_id === undefined,
    )
  );
}
function checked(v: unknown, after: string): v is UserPage {
  if (
    !record(v) ||
    !keys(v, ["items", "next_cursor"]) ||
    !Array.isArray(v.items) ||
    v.items.length > 100
  )
    return false;
  let previous = after;
  for (const u of v.items) {
    if (
      !record(u) ||
      !keys(u, ["id", "email", "name", "status", "created_at", "grants"]) ||
      !uuid(u.id) ||
      u.id <= previous ||
      typeof u.name !== "string" ||
      u.name.length > 160 ||
      typeof u.email !== "string" ||
      u.email.length > 254 ||
      !["invited", "active", "disabled"].includes(String(u.status)) ||
      typeof u.created_at !== "string" ||
      !Number.isFinite(Date.parse(u.created_at)) ||
      !Array.isArray(u.grants) ||
      u.grants.length > 100
    )
      return false;
    for (const g of u.grants) {
      if (
        !record(g) ||
        !keys(g, ["role", "store_id", "seller_code"]) ||
        !["network_admin", "store_manager", "employee"].includes(
          String(g.role),
        ) ||
        (g.store_id !== undefined && !uuid(g.store_id)) ||
        (g.seller_code !== undefined &&
          (typeof g.seller_code !== "string" || g.seller_code.length > 160)) ||
        (g.role === "network_admin"
          ? g.store_id !== undefined
          : g.store_id === undefined)
      )
        return false;
    }
    previous = u.id;
  }
  return (
    v.next_cursor === undefined ||
    (uuid(v.next_cursor) &&
      v.items.length === 100 &&
      v.next_cursor === previous)
  );
}
export function createUsersClient(
  base: string,
  development = false,
): UsersClient {
  createAuthClient(base, "tenant", development);
  const api = createAppClient(new URL(base).origin);
  return {
    async list(scope, after, signal) {
      if (!canReadUsers(scope)) throw new AuthFailure(403);
      if (after && !uuid(after)) throw new AuthFailure(400);
      try {
        const r = await api.GET("/v1/users", {
          credentials: "include",
          cache: "no-store",
          signal: AbortSignal.any([signal, AbortSignal.timeout(12000)]),
          params: { query: after ? { after } : undefined },
        });
        if (r.response.status !== 200)
          throw new AuthFailure(r.response.status, r.error?.type);
        if (!checked(r.data, after)) throw new AuthFailure(502);
        return r.data;
      } catch (e) {
        if (e instanceof AuthFailure) throw e;
        throw new AuthFailure(0);
      }
    },
  };
}
export function usersMessage(e: unknown) {
  if (e instanceof AuthFailure) {
    if (e.status === 401) return "Sua sessão expirou. Verificando seu acesso…";
    if (e.status === 403)
      return "Seu acesso à lista de usuários não está autorizado. Nenhum usuário foi apresentado.";
    if (e.status === 402)
      return "O acesso da rede está indisponível. Nenhum usuário foi apresentado.";
    if (e.status === 404)
      return "A consulta de usuários não está disponível neste ambiente.";
    if (e.status === 502)
      return "A API retornou uma lista incompatível. Nenhum usuário foi apresentado.";
  }
  return "Não foi possível carregar os usuários. Isso não significa que a rede esteja vazia.";
}
