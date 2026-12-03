import { StrictMode } from "react";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { AuthPortal } from "./AuthPortal";
import { createAuthClient, type AuthClient } from "./client";
const token = "A".repeat(43),
  password = "Synthetic first-access password! 2026";
afterEach(() => {
  window.history.replaceState(null, "", "/");
  vi.unstubAllGlobals();
});
function mount() {
  window.history.replaceState(null, "", "/login/convite#token=" + token);
  const client: AuthClient = {
    identity: vi.fn(async () => null),
    login: vi.fn(),
    passkey: vi.fn(),
    logout: vi.fn(),
    resetPassword: vi.fn(),
    acceptFirstAdmin: vi.fn(async () => {}),
  };
  const view = render(
    <StrictMode>
      <AuthPortal realm="tenant" client={client} title="Dash sintético" />
    </StrictMode>,
  );
  return { ...view, client };
}
test("assisted admission captures once, scrubs fragment, sets own password and returns to ordinary login", async () => {
  const { client } = mount();
  await screen.findByRole("heading", {
    name: "Definir senha do primeiro acesso",
  });
  expect(window.location.hash).toBe("");
  fireEvent.change(screen.getByLabelText("Nova senha"), {
    target: { value: password },
  });
  fireEvent.change(screen.getByLabelText("Confirmar nova senha"), {
    target: { value: password },
  });
  fireEvent.click(screen.getByRole("button", { name: "Ativar meu acesso" }));
  await screen.findByRole("heading", { name: "Acesso ativado" });
  expect(client.acceptFirstAdmin).toHaveBeenCalledExactlyOnceWith(
    token,
    password,
    expect.any(AbortSignal),
  );
  expect(client.resetPassword).not.toHaveBeenCalled();
  expect(client.login).not.toHaveBeenCalled();
  expect(localStorage.length + sessionStorage.length).toBe(0);
});
test("leaving admission clears its proof rather than retaining it for a later login", async () => {
  const { client } = mount();
  await screen.findByRole("heading", {
    name: "Definir senha do primeiro acesso",
  });
  await act(async () => window.dispatchEvent(new Event("pagehide")));
  expect(
    screen.getByRole("heading", { name: "Link indisponível" }),
  ).toBeVisible();
  expect(client.acceptFirstAdmin).not.toHaveBeenCalled();
});
test("client exposes first-admin acceptance only in tenant realm with strict mutation transport", async () => {
  const fetch = vi.fn<typeof globalThis.fetch>(
    async () => new Response(null, { status: 204 }),
  );
  vi.stubGlobal("fetch", fetch);
  const client = createAuthClient("https://api.example.test", "tenant");
  await client.acceptFirstAdmin!(token, password);
  const request = fetch.mock.calls[0]?.[0] as unknown as Request;
  expect(request.url).toBe(
    "https://api.example.test/v1/auth/first-admin/accept",
  );
  expect(request.credentials).toBe("include");
  expect(request.headers.get("X-CRMF-Request")).toBe("1");
  expect(await request.json()).toEqual({ token, new_password: password });
  expect(
    createAuthClient("https://api.example.test", "platform").acceptFirstAdmin,
  ).toBeUndefined();
});
