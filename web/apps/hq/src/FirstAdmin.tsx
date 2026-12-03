import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import { AuthFailure } from "@crmf/auth";
import {
  firstAdminDestination,
  type FirstAdminClient,
  type FirstAdminState,
} from "./first-admin-client";

export function FirstAdmin({
  client,
  tenantId,
  dashOrigin,
  development = false,
  onExpired,
}: {
  client: FirstAdminClient;
  tenantId: string;
  dashOrigin: string;
  development?: boolean;
  onExpired: () => void;
}) {
  const destination = firstAdminDestination(dashOrigin, development);
  const [state, setState] = useState<FirstAdminState | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [link, setLink] = useState("");
  const [expires, setExpires] = useState("");
  const [copied, setCopied] = useState("");
  const form = useRef<HTMLFormElement>(null);
  const pending = useRef<AbortController | null>(null);
  const locked = useRef(false);
  const epoch = useRef(0);
  const fail = useCallback(
    (failure: unknown) => {
      if (failure instanceof AuthFailure && failure.status === 401) onExpired();
      setError(
        failure instanceof AuthFailure && failure.kind === "recent_mfa_required"
          ? "Saia e entre novamente no QG com sua passkey. A emissão exige login com MFA nos últimos 15 minutos."
          : failure instanceof AuthFailure && failure.kind === "plan_limit"
            ? "O limite de usuários do plano não permite esta admissão."
            : "Não foi possível confirmar a operação. Não repetimos a emissão. Confira o estado; se já houver acesso ativo, não emita outro link. Uma nova emissão pendente exige o mesmo nome/e-mail e substitui a prova anterior.",
      );
    },
    [onExpired],
  );
  const refresh = useCallback(async () => {
    if (locked.current) return;
    locked.current = true;
    setBusy(true);
    setLink("");
    setCopied("");
    setError("");
    const current = ++epoch.current;
    const controller = new AbortController();
    pending.current = controller;
    try {
      const next = await client.state(tenantId, controller.signal);
      if (epoch.current === current && !controller.signal.aborted)
        setState(next);
    } catch (failure) {
      if (epoch.current === current && !controller.signal.aborted) {
        setState(null);
        fail(failure);
      }
    } finally {
      if (epoch.current === current) {
        locked.current = false;
        setBusy(false);
      }
    }
  }, [client, tenantId, fail]);
  useEffect(() => {
    void refresh();
    const clear = () => {
      ++epoch.current;
      pending.current?.abort();
      locked.current = false;
      form.current?.reset();
      setLink("");
      setExpires("");
      setCopied("");
      setBusy(false);
      setState(null);
    };
    const hidden = () => {
      if (document.visibilityState === "hidden") clear();
    };
    window.addEventListener("pagehide", clear);
    document.addEventListener("visibilitychange", hidden);
    return () => {
      ++epoch.current;
      pending.current?.abort();
      locked.current = false;
      window.removeEventListener("pagehide", clear);
      document.removeEventListener("visibilitychange", hidden);
    };
  }, [refresh]);
  useEffect(() => {
    if (!link) return;
    const timer = window.setTimeout(() => {
      setLink("");
      setExpires("");
      setCopied("");
    }, 60000);
    return () => window.clearTimeout(timer);
  }, [link]);
  async function issue(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (locked.current || !state || state.state === "accepted" || !destination)
      return;
    const data = new FormData(event.currentTarget);
    const input = {
      email: String(data.get("email") ?? ""),
      name: String(data.get("name") ?? ""),
      expected_revision: state.revision,
    };
    if (
      data.get("authorized") !== "on" ||
      (state.state === "pending" && data.get("replace") !== "on")
    )
      return;
    locked.current = true;
    setBusy(true);
    setError("");
    setLink("");
    form.current?.reset();
    const current = ++epoch.current;
    const controller = new AbortController();
    pending.current = controller;
    try {
      const receipt = await client.issue(tenantId, input, controller.signal);
      if (epoch.current !== current || controller.signal.aborted) return;
      setState({ state: "pending", revision: receipt.revision });
      setExpires(receipt.expires_at);
      setLink(destination + "#token=" + receipt.token);
    } catch (failure) {
      if (epoch.current === current && !controller.signal.aborted) {
        setState(null);
        fail(failure);
      }
    } finally {
      if (epoch.current === current) {
        locked.current = false;
        setBusy(false);
      }
    }
  }
  return (
    <div className="first-admin">
      <h3>Primeiro administrador da rede</h3>
      <p>
        Acesso a todas as lojas ativas desta rede, separado da conta QG. Não
        cria vínculo de vendedor para Meu desempenho ou Minhas metas.
      </p>
      <p>
        Confirme a identidade e entregue a prova somente ao destinatário
        autorizado, por canal privado. Quem possuir o link poderá definir a
        senha. Não envie senhas ou este link no chat nem em issues. Nenhum
        e-mail é enviado automaticamente.
      </p>
      {!destination && (
        <p role="alert">
          Destino HTTPS do Dash não configurado. A emissão está indisponível.
        </p>
      )}
      {error && (
        <p role="alert" className="networks-banner networks-error">
          {error}
        </p>
      )}
      {state?.state === "accepted" ? (
        <p role="status">
          Primeiro acesso aceito. O destinatário deve entrar com suas próprias
          credenciais e concluir o MFA quando exigido.
        </p>
      ) : (
        <>
          {!state ? (
            <p role="status">
              Confira o estado antes de emitir o primeiro acesso.
            </p>
          ) : (
            !link && (
              <form ref={form} onSubmit={(event) => void issue(event)}>
                <label>
                  Nome do destinatário
                  <input
                    name="name"
                    autoComplete="off"
                    required
                    maxLength={200}
                    disabled={busy}
                  />
                </label>
                <label>
                  E-mail de login
                  <input
                    name="email"
                    type="email"
                    autoComplete="off"
                    required
                    maxLength={320}
                    disabled={busy}
                  />
                </label>
                <label>
                  <input
                    name="authorized"
                    type="checkbox"
                    required
                    disabled={busy}
                  />
                  Confirmei a identidade e autorizo esta pessoa como
                  administradora da rede.
                </label>
                {state.state === "pending" && (
                  <label>
                    <input
                      name="replace"
                      type="checkbox"
                      required
                      disabled={busy}
                    />
                    Reemitir para o mesmo nome/e-mail e invalidar o link
                    anterior. Não trocar a identidade.
                  </label>
                )}
                <button
                  type="submit"
                  disabled={
                    busy || !destination || state.revision >= 2147483647
                  }
                >
                  {busy
                    ? "Emitindo…"
                    : state.state === "pending"
                      ? "Substituir prova pendente"
                      : "Emitir primeiro acesso"}
                </button>
              </form>
            )
          )}
        </>
      )}
      {link && (
        <section aria-label="Prova de primeiro acesso">
          <p role="status">
            Prova emitida. Visível por até 60 segundos e apagada ao sair ou
            ocultar a página. Válida até{" "}
            {new Date(expires).toLocaleString("pt-BR")}.
          </p>
          <label>
            Link privado de uso único
            <input
              readOnly
              value={link}
              autoComplete="off"
              spellCheck={false}
            />
          </label>
          <button
            type="button"
            onClick={() =>
              void navigator.clipboard.writeText(link).then(
                () =>
                  setCopied(
                    "Link copiado. Proteja também a área de transferência.",
                  ),
                () =>
                  setCopied("Não foi possível copiar. Use o campo do link."),
              )
            }
          >
            Copiar link privado
          </button>
          <button
            type="button"
            onClick={() => {
              setLink("");
              setExpires("");
              setCopied("");
            }}
          >
            Apagar prova desta tela
          </button>
          {copied && <p role="status">{copied}</p>}
        </section>
      )}
      <button type="button" disabled={busy} onClick={() => void refresh()}>
        Conferir estado do primeiro acesso
      </button>
    </div>
  );
}
