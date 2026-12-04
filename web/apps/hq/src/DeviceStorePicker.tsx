import { useState } from "react";
import type { DeviceOverviewRow } from "./device-sync-client";

/** Search remains server-side; only presentation and keyboard focus live here. */
export function DeviceStorePicker({
  rows,
  value,
  selected,
  query,
  onQuery,
  onSelect,
  loading,
  failed,
  locked,
  more,
}: {
  rows: DeviceOverviewRow[];
  value: string;
  selected?: string;
  query: string;
  onQuery: (q: string) => void;
  onSelect: (id: string) => void;
  loading: boolean;
  failed: boolean;
  locked: boolean;
  more?: React.ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const available = rows
    .map((r, i) => (r.device.status === "none" ? i : -1))
    .filter((i) => i >= 0);
  function choose(index: number) {
    const row = rows[index];
    if (!row || row.device.status !== "none") return;
    onSelect(row.store.id);
    onQuery("");
    setOpen(false);
    setActive(-1);
  }
  return (
    <div
      className="device-store-picker"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false);
      }}
    >
      <label htmlFor="device-store-input">Loja</label>
      <input
        id="device-store-input"
        role="combobox"
        aria-label="Buscar loja por nome ou código"
        aria-autocomplete="list"
        aria-expanded={open}
        aria-controls="device-store-list"
        aria-activedescendant={
          open && active >= 0 ? `device-store-option-${active}` : undefined
        }
        autoComplete="off"
        placeholder="Buscar loja por nome ou código"
        disabled={locked}
        value={open ? query : (selected ?? query)}
        onFocus={() => setOpen(true)}
        onChange={(e) => {
          onQuery(e.target.value);
          setActive(-1);
          setOpen(true);
        }}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            setOpen(false);
            setActive(-1);
          }
          if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            e.preventDefault();
            setOpen(true);
            const index = available.indexOf(active);
            const next =
              e.key === "ArrowDown"
                ? (index + 1) % available.length
                : index <= 0
                  ? available.length - 1
                  : index - 1;
            setActive(available[next] ?? -1);
          }
          if (e.key === "Enter" && open) {
            e.preventDefault();
            choose(active);
          }
        }}
      />
      {open && (
        <div className="device-store-dropdown">
          <div id="device-store-list" role="listbox" aria-label="Lojas da rede">
            {rows.map((r, i) => {
              const occupied = r.device.status !== "none";
              const pending = r.device.status === "pending";
              return (
                <div
                  id={`device-store-option-${i}`}
                  key={r.store.id}
                  role="option"
                  aria-selected={value === r.store.id}
                  aria-disabled={occupied}
                  className={active === i ? "is-highlighted" : undefined}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => choose(i)}
                >
                  <div>
                    <strong>{r.store.name}</strong> · código {r.store.code}
                    {occupied && (
                      <small>
                        {pending
                          ? "Há um cadastro aguardando pareamento. Conclua ou cancele esse cadastro."
                          : "Já tem dispositivo ativo. Use Trocar servidor no detalhe."}
                      </small>
                    )}
                  </div>
                  <span
                    className={`qg-pill ${occupied ? (pending ? "warn" : "ok") : "neutral"}`}
                  >
                    {occupied
                      ? pending
                        ? "Aguardando pareamento"
                        : "Já tem dispositivo ativo"
                      : "Sem dispositivo"}
                  </span>
                </div>
              );
            })}
          </div>
          <div className="device-store-search-note">
            {failed ? (
              <span role="alert">Não foi possível consultar as lojas.</span>
            ) : loading ? (
              <span role="status">Carregando lojas…</span>
            ) : (
              `${rows.length} loja(s) encontrada(s)${query ? ` para “${query}”` : " · digite o nome ou o código para filtrar"}`
            )}
            {more}
          </div>
        </div>
      )}
      {!open && selected && (
        <div>
          <span className="qg-pill neutral">
            {locked ? "Loja da troca" : "Sem dispositivo"}
          </span>
        </div>
      )}
      <small>
        Cada loja tem no máximo um dispositivo ativo ou aguardando pareamento.
      </small>
    </div>
  );
}

export function DeviceWizardSteps({ step = 0 }: { step?: number }) {
  return (
    <ol className="device-wizard-steps" aria-label="Etapas do cadastro">
      {["Loja e filial", "Código de pareamento", "Primeira sincronização"].map(
        (text, i) => (
          <li
            key={text}
            className={i < step ? "is-complete" : undefined}
            aria-current={i === step ? "step" : undefined}
          >
            <span aria-hidden="true">{i < step ? "✓" : i + 1}</span>
            {text}
          </li>
        ),
      )}
    </ol>
  );
}
