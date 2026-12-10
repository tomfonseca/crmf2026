import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  QueryClient,
  QueryClientProvider,
  useQuery,
} from "@tanstack/react-query";
import { AuthFailure, useScope } from "@crmf/auth";
import { Badge, Icon, MobileBrand, Notifications } from "@crmf/ui";
import { type DashClient, dashError } from "./live-client";
import {
  civilTodayUTC,
  monthRange,
  reportNotice,
  validRange,
} from "./live-data";
import { LivePerformance, LiveGoals } from "./LivePages";
import { NetworkUsers } from "./NetworkUsers";
import { TodayPage } from "./TodayPage";
import type { TodayClient } from "./today-client";
import { OverviewPage } from "./OverviewPage";
import { canOverview, type OverviewClient } from "./overview-client";
import { canReadUsers, type UsersClient } from "./users-client";
import "@crmf/ui/styles.css";
import "./dashboard.css";
import "./live.css";

type Actions = { onAccount: () => void; onLogout: () => void; busy: boolean };
type Props = {
  client: DashClient;
  today?: TodayClient;
  overview?: OverviewClient;
  users?: UsersClient;
  theme: "dark" | "light";
  toggleTheme: () => void;
  actions: Actions;
  onExpired: () => void;
};
const pages = [
  {
    path: "/visao-geral",
    label: "Visão geral",
    menu: "Visão geral",
    icon: "dashboard",
  },
  { path: "/hoje", label: "Hoje", menu: "Hoje", icon: "clock" },
  {
    path: "/meu-desempenho",
    label: "Meu desempenho",
    menu: "Meu desempenho",
    icon: "dashboard",
  },
  {
    path: "/minhas-metas",
    label: "Minhas metas",
    menu: "Minhas metas",
    icon: "target",
  },
  {
    path: "/usuarios",
    label: "Usuários da rede",
    menu: "Usuários da rede",
    icon: "users",
  },
] as const;
const allowedPath = (path: string, overview = false) =>
  path === "/" && overview
    ? "/visao-geral"
    : ["/minhas-metas", "/usuarios", "/hoje", "/visao-geral"].includes(path)
      ? path
      : "/meu-desempenho";
function firstRange() {
  const today = civilTodayUTC();
  return monthRange(Number(today.slice(0, 4)), Number(today.slice(5, 7)));
}
export function LiveDashboard(props: Props) {
  const [cache] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            retry: false,
            gcTime: 0,
            staleTime: 0,
            refetchOnWindowFocus: false,
          },
        },
      }),
  );
  useEffect(() => () => cache.clear(), [cache]);
  return (
    <QueryClientProvider client={cache}>
      <Workspace {...props} cache={cache} />
    </QueryClientProvider>
  );
}
function Workspace({
  client,
  today,
  overview,
  users,
  theme,
  toggleTheme,
  actions,
  onExpired,
  cache,
}: Props & { cache: QueryClient }) {
  const scope = useScope();
  const canSeeOverview = canOverview(scope);
  const landing = canSeeOverview ? "/visao-geral" : "/meu-desempenho";
  const [path, setPath] = useState(() =>
    allowedPath(window.location.pathname, canSeeOverview),
  );
  const isUsers = path === "/usuarios";
  const isToday = path === "/hoje";
  const isOverview = path === "/visao-geral";
  const isReport = !isUsers && !isToday && !isOverview;
  const visiblePages = pages.filter(
    (p) =>
      (p.path !== "/usuarios" || (!!users && canReadUsers(scope))) &&
      (p.path !== "/visao-geral" || canSeeOverview),
  );
  const pageTitle = pages.find((p) => p.path === path)!.label;
  useEffect(() => {
    if (!isReport) {
      void cache.cancelQueries({ queryKey: ["dash"] });
      void cache.cancelQueries({ queryKey: ["dash-year"] });
    }
  }, [isReport, cache]);
  const [range, setRange] = useState(firstRange),
    [store, setStore] = useState("");
  const [draft, setDraft] = useState(range),
    [filterError, setFilterError] = useState("");
  const [collapsed, setCollapsed] = useState(() => {
    try {
      const stored = localStorage.getItem("crmf.dash.sidebar");
      return stored
        ? stored === "collapsed"
        : matchMedia("(min-width:992px) and (max-width:1279px)").matches;
    } catch {
      return false;
    }
  });
  const [drawer, setDrawer] = useState(false),
    [search, setSearch] = useState(""),
    [help, setHelp] = useState(false),
    [concealed, setConcealed] = useState(false);
  const sidebar = useRef<HTMLElement>(null),
    mobileTrigger = useRef<HTMLButtonElement>(null),
    helpDialog = useRef<HTMLDialogElement>(null);
  const periodTouched = useRef(false);
  const year = Number(range.from.slice(0, 4)),
    month = Number(range.from.slice(5, 7));
  const query = useQuery({
    queryKey: [
      "dash",
      scope.user_id,
      scope.tenant_id,
      scope.store_ids,
      range,
      store,
    ],
    queryFn: ({ signal }) =>
      client.read(scope, range.from, range.to, store || undefined, signal),
    enabled: !concealed && isReport && validRange(range.from, range.to),
  });
  const annual = useQuery({
    queryKey: [
      "dash-year",
      scope.user_id,
      scope.tenant_id,
      scope.store_ids,
      year,
      store,
    ],
    queryFn: ({ signal }) =>
      client.read(
        scope,
        `${year}-01-01`,
        `${year}-12-31`,
        store || undefined,
        signal,
      ),
    enabled: !concealed && path === "/meu-desempenho" && query.isSuccess,
  });
  const raw = query.isSuccess && !query.isFetching ? query.data : undefined;
  const sourceToday =
    raw?.store_options.find((s) => s.id === store)?.today ??
    raw?.store_options[0]?.today;
  // Keep the last known policy while a different month or store is loading.
  // No report values are reused or persisted by the filters.
  const [knownHistoryFrom, setKnownHistoryFrom] = useState<string>();
  const historyFrom = query.data?.history_from;
  useEffect(() => {
    if (historyFrom) setKnownHistoryFrom(historyFrom);
  }, [historyFrom]);
  const minimumDate = historyFrom ?? knownHistoryFrom ?? "2000-01-01";
  const minimumYear = Number(minimumDate.slice(0, 4));
  const minimumMonth = Number(minimumDate.slice(5, 7));
  const currentYear = Math.max(
    year,
    Number((sourceToday ?? civilTodayUTC()).slice(0, 4)),
  );
  const sourcePeriod = sourceToday;
  const needsDefaultZone =
    !periodTouched.current &&
    sourcePeriod &&
    range.from.slice(0, 7) !== sourcePeriod.slice(0, 7);
  const data = needsDefaultZone ? undefined : raw;
  useLayoutEffect(() => {
    if (needsDefaultZone && sourcePeriod)
      setRange(
        monthRange(
          Number(sourcePeriod.slice(0, 4)),
          Number(sourcePeriod.slice(5, 7)),
        ),
      );
  }, [needsDefaultZone, sourcePeriod]);
  useEffect(() => setDraft(range), [range]);
  useEffect(() => {
    const pop = () => {
      setPath(allowedPath(window.location.pathname, canSeeOverview));
      setDrawer(false);
    };
    window.addEventListener("popstate", pop);
    return () => window.removeEventListener("popstate", pop);
  }, [canSeeOverview]);
  useEffect(() => {
    if (
      (query.error instanceof AuthFailure && query.error.status === 401) ||
      (annual.error instanceof AuthFailure && annual.error.status === 401)
    )
      onExpired();
  }, [query.error, annual.error, onExpired]);
  useEffect(() => {
    function hide() {
      setConcealed(true);
      void cache.cancelQueries();
      cache.clear();
    }
    function visible() {
      if (document.hidden) hide();
      else onExpired();
    }
    window.addEventListener("pagehide", hide);
    document.addEventListener("visibilitychange", visible);
    return () => {
      window.removeEventListener("pagehide", hide);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [cache, onExpired]);
  useEffect(() => {
    if (!drawer) return;
    const prior = document.activeElement;
    sidebar.current?.querySelector<HTMLAnchorElement>("a")?.focus();
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    function key(e: KeyboardEvent) {
      if (e.key === "Escape") {
        setDrawer(false);
        mobileTrigger.current?.focus();
      }
      if (e.key === "Tab") {
        const controls =
          sidebar.current?.querySelectorAll<HTMLElement>("a,button");
        if (!controls?.length) return;
        const first = controls[0],
          last = controls[controls.length - 1];
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    }
    document.addEventListener("keydown", key);
    return () => {
      document.body.style.overflow = overflow;
      document.removeEventListener("keydown", key);
      if (prior instanceof HTMLElement) prior.focus();
    };
  }, [drawer]);
  useEffect(() => {
    if (help) {
      helpDialog.current?.showModal();
    }
  }, [help]);
  function navigate(next: string) {
    if (next === "/meu-desempenho") setRange(monthRange(year, month));
    setPath(allowedPath(next, canSeeOverview));
    window.history.pushState(null, "", next);
    window.dispatchEvent(new PopStateEvent("popstate"));
    setDrawer(false);
    setSearch("");
  }
  function apply(next: { from: string; to: string }) {
    if (!validRange(next.from, next.to)) {
      setFilterError("Informe datas válidas, em ordem, com até 366 dias.");
      return;
    }
    if (next.from < minimumDate) {
      setFilterError(
        `O histórico do plano começa em ${minimumDate.split("-").reverse().join("/")}.`,
      );
      return;
    }
    periodTouched.current = true;
    setFilterError("");
    setRange(next);
  }
  function reset() {
    const today = sourcePeriod ?? sourceToday ?? civilTodayUTC();
    apply(monthRange(Number(today.slice(0, 4)), Number(today.slice(5, 7))));
  }
  function toggleSidebar() {
    const next = !collapsed;
    setCollapsed(next);
    try {
      localStorage.setItem(
        "crmf.dash.sidebar",
        next ? "collapsed" : "expanded",
      );
    } catch {
      /* Preference only. */
    }
  }
  function refresh() {
    void query.refetch();
    if (path === "/meu-desempenho") void annual.refetch();
  }
  const busy = query.isFetching || actions.busy;
  if (concealed)
    return (
      <main className="live-locked">
        <h1>CRM Farma</h1>
        <p role="status">
          Conteúdo oculto. Seu acesso será verificado ao voltar.
        </p>
      </main>
    );
  return (
    <div className="dashboard" data-theme={theme} data-collapsed={collapsed}>
      <p className="sr-only" role="status">
        Sessão autenticada.
      </p>
      <a className="skip-link" href="#main-content">
        Pular para o conteúdo
      </a>
      {drawer && (
        <button
          className="sidebar-scrim"
          aria-label="Fechar menu"
          onClick={() => setDrawer(false)}
        />
      )}
      <aside
        ref={sidebar}
        className="sidebar"
        data-mobile-open={drawer}
        role={drawer ? "dialog" : undefined}
        aria-modal={drawer || undefined}
        aria-label="Barra lateral"
      >
        <a
          className="brand"
          href={landing}
          onClick={(e) => {
            e.preventDefault();
            navigate(landing);
          }}
          aria-label="CRM Farma — início"
        >
          <span className="brand-mark">C</span>
          <span className="sidebar-label brand-name">CRM Farma</span>
          <span className="sidebar-label">
            <Badge tone="accent">{canReadUsers(scope) ? "Rede" : "Loja"}</Badge>
          </span>
        </a>
        <button
          className="icon-button sidebar-close"
          aria-label="Fechar navegação lateral"
          onClick={() => setDrawer(false)}
        >
          <Icon name="close" />
        </button>
        <nav className="main-nav" aria-label="Menu principal">
          <span className="sidebar-label nav-caption">
            {canSeeOverview ? "Análises" : "Meu espaço"}
          </span>
          {visiblePages.map((p) => (
            <div key={p.path}>
              {p.path === "/usuarios" && (
                <span className="sidebar-label nav-caption">Administração</span>
              )}
              <a
                href={p.path}
                className={`nav-link ${path === p.path ? "is-active" : ""}`}
                aria-label={p.menu}
                title={collapsed ? p.menu : undefined}
                aria-current={path === p.path ? "page" : undefined}
                onClick={(e) => {
                  e.preventDefault();
                  navigate(p.path);
                }}
              >
                <Icon name={p.icon} />
                <span className="sidebar-label">{p.menu}</span>
              </a>
            </div>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <button
            className="nav-link"
            aria-label="Documentação"
            onClick={() => setHelp(true)}
          >
            <Icon name="help" />
            <span className="sidebar-label">Documentação</span>
          </button>
        </div>
      </aside>
      <div className="workspace">
        <header className="topbar">
          <button
            className="icon-button desktop-menu"
            aria-label={
              collapsed ? "Expandir menu lateral" : "Recolher menu lateral"
            }
            aria-expanded={!collapsed}
            onClick={toggleSidebar}
          >
            <Icon name="menu" />
          </button>
          <button
            ref={mobileTrigger}
            className="icon-button mobile-menu"
            aria-label="Abrir navegação"
            aria-expanded={drawer}
            onClick={() => setDrawer(!drawer)}
          >
            <Icon name="menu" />
          </button>
          <MobileBrand />
          <div className="shell-search">
            <label className="sr-only" htmlFor="live-search">
              Buscar páginas
            </label>
            <Icon name="search" size={16} />
            <input
              id="live-search"
              type="search"
              placeholder="Buscar…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Escape") setSearch("");
              }}
            />
            {search && (
              <div className="search-results">
                {visiblePages
                  .filter((p) =>
                    p.label
                      .toLocaleLowerCase("pt-BR")
                      .includes(search.toLocaleLowerCase("pt-BR")),
                  )
                  .map((p) => (
                    <a
                      key={p.path}
                      href={p.path}
                      onClick={(e) => {
                        e.preventDefault();
                        navigate(p.path);
                      }}
                    >
                      {p.label}
                    </a>
                  ))}
              </div>
            )}
          </div>
          <div className="header-actions">
            <button
              className="icon-button"
              aria-label={
                theme === "dark" ? "Usar tema claro" : "Usar tema escuro"
              }
              onClick={toggleTheme}
            >
              <Icon name={theme === "dark" ? "sun" : "moon"} />
            </button>
            <Notifications />
            {isReport && (
              <label className="live-store">
                <span className="live-store-icon">
                  <Icon name="store" />
                </span>
                <span className="sr-only">Loja</span>
                <select
                  aria-label="Loja"
                  value={store}
                  disabled={busy || !data?.store_options.length}
                  onChange={(e) => setStore(e.target.value)}
                >
                  <option value="">Todas as lojas permitidas</option>
                  {data?.store_options.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <details
              className="popover-anchor live-account"
              onKeyDown={(e) => {
                if (e.key === "Escape") {
                  e.currentTarget.open = false;
                  e.currentTarget.querySelector("summary")?.focus();
                }
              }}
            >
              <summary
                role="button"
                className="user-button"
                aria-label="Abrir opções da conta"
              >
                <span className="avatar">
                  <Icon name="users" />
                </span>
                <span className="user-copy">Minha conta</span>
                <Icon name="chevron" size={16} />
              </summary>
              <div className="popover">
                <button
                  className="nav-link"
                  onClick={actions.onAccount}
                  disabled={actions.busy}
                >
                  Minha conta
                </button>
                <button
                  className="nav-link"
                  onClick={actions.onLogout}
                  disabled={actions.busy}
                >
                  Sair
                </button>
              </div>
            </details>
          </div>
        </header>
        <div className="page-heading">
          <div>
            <nav className="breadcrumb" aria-label="Trilha">
              {isUsers
                ? "Administração"
                : canSeeOverview
                  ? "Análises"
                  : "Meu espaço"}
            </nav>
            <h1 id="page-title">
              {data?.metric_basis === "store" && isReport
                ? path === "/meu-desempenho"
                  ? "Desempenho da loja"
                  : pageTitle
                : pageTitle}
            </h1>
          </div>
          <div className="page-actions">
            {!isReport ? null : path === "/meu-desempenho" ? (
              <div className="filters-row">
                <label className="sr-only" htmlFor="live-month">
                  Mês
                </label>
                <select
                  id="live-month"
                  value={month}
                  onChange={(e) =>
                    apply(monthRange(year, Number(e.target.value)))
                  }
                >
                  {Array.from({ length: 12 }, (_, i) => (
                    <option
                      key={i}
                      value={i + 1}
                      disabled={year === minimumYear && i + 1 < minimumMonth}
                    >
                      {new Date(Date.UTC(2000, i, 1)).toLocaleDateString(
                        "pt-BR",
                        { month: "long", timeZone: "UTC" },
                      )}
                    </option>
                  ))}
                </select>
                <label className="sr-only" htmlFor="live-year">
                  Ano
                </label>
                <select
                  id="live-year"
                  value={year}
                  onChange={(e) => {
                    const nextYear = Number(e.target.value);
                    apply(
                      monthRange(
                        nextYear,
                        nextYear === minimumYear
                          ? Math.max(month, minimumMonth)
                          : month,
                      ),
                    );
                  }}
                >
                  {Array.from(
                    { length: currentYear - minimumYear + 1 },
                    (_, i) => currentYear - i,
                  ).map((y) => (
                    <option key={y}>{y}</option>
                  ))}
                </select>
                <Badge tone="neutral">
                  {data?.metrics.status === "complete"
                    ? "Cobertura completa"
                    : data?.metrics.status === "partial"
                      ? "Dados parciais"
                      : "Sem base confirmada"}
                </Badge>
              </div>
            ) : (
              <form
                className="filters-row goals-filters"
                onSubmit={(e) => {
                  e.preventDefault();
                  apply(draft);
                }}
              >
                <label>
                  Data inicial
                  <input
                    type="date"
                    min={minimumDate}
                    max="2100-12-31"
                    required
                    value={draft.from}
                    onChange={(e) =>
                      setDraft({ ...draft, from: e.target.value })
                    }
                  />
                </label>
                <label>
                  Data final
                  <input
                    type="date"
                    min={minimumDate}
                    max="2100-12-31"
                    required
                    value={draft.to}
                    onChange={(e) => setDraft({ ...draft, to: e.target.value })}
                  />
                </label>
                <button className="button" type="button" onClick={reset}>
                  Mês atual
                </button>
                <button
                  className="button button--ghost"
                  type="button"
                  onClick={reset}
                >
                  Limpar filtros
                </button>
                <button className="button button--primary" type="submit">
                  <Icon name="search" size={16} />
                  Buscar
                </button>
              </form>
            )}
            {isReport && (
              <button
                className="button button--primary"
                disabled={busy}
                onClick={refresh}
              >
                <Icon name="refresh" size={16} />
                Atualizar
              </button>
            )}
          </div>
        </div>
        <main
          id="main-content"
          className="page-content"
          aria-labelledby="page-title"
          tabIndex={-1}
        >
          {isReport && filterError && (
            <div className="alert alert--error" role="alert">
              {filterError}
            </div>
          )}
          {isOverview ? (
            <OverviewPage
              client={overview}
              theme={theme}
              onExpired={onExpired}
            />
          ) : isToday ? (
            <TodayPage client={today} theme={theme} onExpired={onExpired} />
          ) : isUsers ? (
            <NetworkUsers client={users} onExpired={onExpired} />
          ) : query.isError ? (
            <div className="alert alert--error" role="alert">
              <p>{dashError(query.error)}</p>
              <button className="button" onClick={refresh}>
                Tentar novamente
              </button>
            </div>
          ) : !data ? (
            <p role="status">Carregando indicadores da API…</p>
          ) : (
            <>
              <p className="live-data-notice" role="status">
                {reportNotice(data)}
              </p>
              <p className="muted small">
                Período solicitado: {range.from} a {range.to}. Recorte por loja
                respeita o calendário da loja e o início do histórico contratado
                em São Paulo.
              </p>
              {path === "/meu-desempenho" ? (
                <LivePerformance
                  report={data}
                  annual={
                    annual.isSuccess && !annual.isFetching
                      ? annual.data
                      : undefined
                  }
                  annualError={
                    annual.isError ? dashError(annual.error) : undefined
                  }
                  year={year}
                  theme={theme}
                  onGoals={() => navigate("/minhas-metas")}
                />
              ) : (
                <LiveGoals
                  key={`${store}:${range.from}:${range.to}`}
                  report={data}
                  theme={theme}
                />
              )}
              <p className="muted small">
                {data.metrics.data_as_of
                  ? `Processamento confirmado (referência mais antiga da base exibida): ${new Date(data.metrics.data_as_of).toLocaleString("pt-BR", { timeZone: "UTC" })} UTC.`
                  : "Sem processamento de vendas confirmado para o recorte."}
              </p>
            </>
          )}
        </main>
        <footer className="footer">
          <button className="text-button" onClick={() => setHelp(true)}>
            Documentação
          </button>
          <span>CRM Farma · v0.0.0</span>
        </footer>
      </div>
      {help && (
        <dialog
          className="dashboard-dialog"
          ref={helpDialog}
          onCancel={() => setHelp(false)}
          onClose={() => setHelp(false)}
          aria-labelledby="live-help-title"
        >
          <div className="dialog-body">
            <h2 id="live-help-title">Sobre os indicadores</h2>
            <p>
              Estas telas usam a API autenticada. Sem carga ou homologação,
              indicadores ficam indisponíveis. Não representam venda zero nem
              loja offline.
            </p>
            <p>
              Metas, custos, calendário e comparações dependem de validação. As
              demais métricas não são presumidas por esta interface. A consulta
              de usuários da rede usa permissões reais e não depende de vendas
              carregadas.
            </p>
            <button
              className="button button--primary"
              onClick={() => helpDialog.current?.close()}
            >
              Entendi
            </button>
          </div>
        </dialog>
      )}
    </div>
  );
}
