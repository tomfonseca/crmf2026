import { StrictMode } from "react";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { AuthFailure } from "@crmf/auth";
import { FirstAdmin } from "./FirstAdmin";
import {
  firstAdminDestination,
  type FirstAdminClient,
  type FirstAdminReceipt,
} from "./first-admin-client";
const id = "00000000-0000-7000-8000-000000000001";
const token = "A".repeat(43);
const receipt: FirstAdminReceipt = {
  token,
  revision: 1,
  expires_at: new Date(Date.now() + 71000).toISOString(),
};
afterEach(() => vi.useRealTimers());
function mount(client: FirstAdminClient) {
  return render(
    <StrictMode>
      <FirstAdmin
        client={client}
        tenantId={id}
        dashOrigin="https://dash.example.test"
        onExpired={vi.fn()}
      />
    </StrictMode>,
  );
}
function submit() {
  fireEvent.change(screen.getByLabelText("Nome do destinatário"), {
    target: { value: "Synthetic administrator" },
  });
  fireEvent.change(screen.getByLabelText("E-mail de login"), {
    target: { value: "recipient@example.test" },
  });
  fireEvent.click(screen.getByLabelText(/Confirmei a identidade/));
  fireEvent.submit(
    screen
      .getByRole("button", { name: "Emitir primeiro acesso" })
      .closest("form")!,
  );
}
test("strict lifecycle ignores an issuance arriving after the page is left", async () => {
  let finish!: (value: FirstAdminReceipt) => void;
  const client: FirstAdminClient = {
    state: vi.fn<FirstAdminClient["state"]>(async () => ({
      state: "not_issued",
      revision: 0,
    })),
    issue: vi.fn<FirstAdminClient["issue"]>(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    ),
  };
  const view = mount(client);
  await screen.findByLabelText("Nome do destinatário");
  submit();
  expect(client.issue).toHaveBeenCalledOnce();
  expect(screen.getByLabelText("E-mail de login")).toHaveValue("");
  await act(async () => {
    window.dispatchEvent(new Event("pagehide"));
    finish(receipt);
  });
  expect(screen.queryByLabelText("Link privado de uso único")).toBeNull();
  expect(document.body.textContent).not.toContain(token);
  expect(localStorage.length + sessionStorage.length).toBe(0);
  view.unmount();
});
test("proof leaves DOM after sixty seconds; no automatic reissue or polling", async () => {
  const client: FirstAdminClient = {
    state: vi.fn<FirstAdminClient["state"]>(async () => ({
      state: "not_issued",
      revision: 0,
    })),
    issue: vi.fn(async () => receipt),
  };
  mount(client);
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: "Emitir primeiro acesso" }),
    ).toBeEnabled(),
  );
  vi.useFakeTimers();
  await act(async () => {
    submit();
  });
  expect(screen.getByLabelText("Link privado de uso único")).toHaveValue(
    "https://dash.example.test/login/convite#token=" + token,
  );
  await act(async () => vi.advanceTimersByTime(60001));
  expect(screen.queryByLabelText("Link privado de uso único")).toBeNull();
  expect(client.issue).toHaveBeenCalledOnce();
  expect(client.state).toHaveBeenCalledTimes(2); // StrictMode dependency setup only.
});
test("uncertain write requires an explicit status check, never retry", async () => {
  const client: FirstAdminClient = {
    state: vi.fn<FirstAdminClient["state"]>(async () => ({
      state: "not_issued",
      revision: 0,
    })),
    issue: vi.fn(async () => {
      throw new AuthFailure(0);
    }),
  };
  mount(client);
  await screen.findByLabelText("Nome do destinatário");
  submit();
  await screen.findByRole("alert");
  expect(
    screen.queryByRole("button", { name: "Emitir primeiro acesso" }),
  ).toBeNull();
  expect(client.issue).toHaveBeenCalledOnce();
});
test("proof link destination is explicit and refuses credentials, paths and insecure public origins", () => {
  for (const origin of [
    "",
    "http://public.example.test",
    "https://user:pass@dash.example.test",
    "https://dash.example.test/login",
    "https://dash.example.test/#other",
    "https://dash.example.test/?token=anything",
  ])
    expect(firstAdminDestination(origin)).toBeNull();
  expect(firstAdminDestination("http://localhost:5174", true)).toBe(
    "http://localhost:5174/login/convite",
  );
  expect(firstAdminDestination("http://localhost:5174")).toBeNull();
});
