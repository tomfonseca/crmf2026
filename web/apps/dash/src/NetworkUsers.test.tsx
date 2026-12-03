import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import {
  AuthFailure,
  AuthPortal,
  type AuthClient,
  type Identity,
} from "@crmf/auth";
import { LiveDashboard } from "./LiveDashboard";
import { type UsersClient, type UserPage } from "./users-client";
import { dashIdentity } from "../../../test/dash-fixtures";
vi.mock("@crmf/charts", () => ({ LineChart: () => null, Donut: () => null }));
const admin: Identity = {
  ...dashIdentity,
  grants: [{ role: "network_admin" }],
};
const person: UserPage["items"][number] = {
  id: "10000000-0000-4000-8000-000000000001",
  name: "Pessoa sintética",
  email: "pessoa@example.invalid",
  status: "active",
  created_at: "2026-01-01T00:00:00Z",
  grants: [{ role: "network_admin" }],
};
function workspace(users: UsersClient, identity = admin, onExpired = vi.fn()) {
  const auth: AuthClient = {
    identity: async () => identity,
    realm: "tenant",
    login: async () => ({ status: "authenticated" }),
    passkey: async () => ({ status: "authenticated" }),
    logout: async () => {},
  };
  const read = vi.fn(async () => {
    throw new Error("users must not read analytics");
  });
  const view = render(
    <AuthPortal
      client={auth}
      title="Teste"
      renderWorkspace={(actions) => (
        <LiveDashboard
          client={{ read }}
          users={users}
          theme="light"
          toggleTheme={() => {}}
          actions={actions}
          onExpired={onExpired}
        />
      )}
    />,
  );
  return { ...view, read, onExpired };
}
beforeEach(() => {
  window.history.replaceState(null, "", "/usuarios");
  localStorage.clear();
  sessionStorage.clear();
});
it("opens the read-only admin list even without analytical data and persists no identities", async () => {
  const list = vi.fn(async () => ({ items: [person] }));
  const { read } = workspace({ list });
  expect(await screen.findByText("Pessoa sintética")).toBeVisible();
  expect(screen.getByText("Ativo")).toBeVisible();
  expect(screen.getByText(/Administrador da rede/)).toBeVisible();
  expect(
    screen.getByRole("heading", { name: "Usuários da rede" }),
  ).toBeVisible();
  expect(read).not.toHaveBeenCalled();
  expect(list).toHaveBeenCalledTimes(1);
  expect(
    screen.queryByRole("combobox", { name: "Loja" }),
  ).not.toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: /Convidar/ }),
  ).not.toBeInTheDocument();
  expect(Object.values(localStorage).join("")).not.toContain("Pessoa");
  expect(sessionStorage.length).toBe(0);
});
it("never shows old names after a failed refresh or treats failure as an empty network", async () => {
  let fail = false;
  workspace({
    list: async () => {
      if (fail) throw new AuthFailure(503);
      return { items: [person] };
    },
  });
  await screen.findByText(person.name);
  fail = true;
  fireEvent.click(screen.getByRole("button", { name: "Atualizar usuários" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "não significa que a rede esteja vazia",
  );
  expect(screen.queryByText(person.email)).not.toBeInTheDocument();
  expect(
    screen.queryByText(/Nenhum usuário encontrado/),
  ).not.toBeInTheDocument();
});
it("does not request users or reveal an admin menu to an employee on a direct URL", async () => {
  const list = vi.fn(async () => ({ items: [person] }));
  workspace({ list }, dashIdentity);
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Somente administradores",
  );
  expect(list).not.toHaveBeenCalled();
  expect(
    screen.queryByRole("link", { name: "Usuários da rede" }),
  ).not.toBeInTheDocument();
});
it("replaces rather than appends pages and retains the cursor on a failed next page", async () => {
  const cursor = "10000000-0000-4000-8000-000000000100";
  let fail = true;
  const list = vi.fn(async (_scope: Identity, after: string) => {
    if (after) {
      if (fail) throw new AuthFailure(503);
      return {
        items: [
          { ...person, name: "Segunda página", status: "disabled" as const },
        ],
      };
    }
    return { items: [person], next_cursor: cursor };
  });
  workspace({ list });
  await screen.findByText(person.name);
  fireEvent.click(screen.getByRole("button", { name: "Próxima página" }));
  await screen.findByRole("alert");
  expect(screen.queryByText(person.name)).not.toBeInTheDocument();
  fail = false;
  fireEvent.click(screen.getByRole("button", { name: "Tentar novamente" }));
  await screen.findByText("Segunda página");
  expect(screen.getByText("Desativado")).toBeVisible();
  expect(list.mock.calls.at(-1)?.[1]).toBe(cursor);
  fireEvent.click(screen.getByRole("button", { name: "Primeira página" }));
  await screen.findByText(person.name);
});
it("clears visible identities on hide and returns 401 to identity revalidation", async () => {
  let fail = false;
  const expired = vi.fn();
  const { unmount } = workspace(
    {
      list: async () => {
        if (fail) throw new AuthFailure(401);
        return { items: [person] };
      },
    },
    admin,
    expired,
  );
  await screen.findByText(person.name);
  fail = true;
  fireEvent.click(screen.getByRole("button", { name: "Atualizar usuários" }));
  await waitFor(() => expect(expired).toHaveBeenCalledOnce());
  unmount();
  workspace({ list: async () => ({ items: [person] }) });
  await screen.findByText(person.name);
  fireEvent(window, new Event("pagehide"));
  await screen.findByText(/Conteúdo oculto/);
  expect(screen.queryByText(person.name)).not.toBeInTheDocument();
});
