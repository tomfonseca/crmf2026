import { fireEvent, render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { DeviceSyncTracks } from "./DeviceSyncTracks";
import { developmentSync } from "./device-development";
import {
  checkSyncDetails,
  checkedDeviceBatch,
  reasonLabel,
} from "./device-sync-details";
const at = "2026-12-01T12:00:00Z";
const failure = {
  at,
  stage: "ciclo" as const,
  track: "hot" as const,
  reason: "timeout",
};
test("legacy cycles disclose unknown metadata, touch/focus and Escape work", () => {
  render(
    <DeviceSyncTracks
      data={{ ...developmentSync(), cycles: "a" }}
      timezone="America/Sao_Paulo"
      onFailure={vi.fn()}
    />,
  );
  const button = screen.getByRole("button", { name: /^Ciclo/ });
  fireEvent.focus(button);
  expect(screen.getByRole("tooltip")).toHaveTextContent(
    "Horário não informado",
  );
  fireEvent.keyDown(button, { key: "Escape" });
  expect(screen.queryByRole("tooltip")).toBeNull();
  fireEvent.click(button);
  expect(screen.getByRole("tooltip")).toHaveTextContent(
    "Duração não informada",
  );
});
test("v4 cycles render without v5 and disclose unknown time", () => {
  render(
    <DeviceSyncTracks
      data={{
        ...developmentSync(),
        cycles: "aprf",
        cycle_log: undefined,
        failures: undefined,
        history_days: [
          { day: "2026-11-30", result: "missing" },
          {
            day: "2026-12-01",
            result: "failed",
            at,
            rows: 3,
            reason: "day_still_hot",
          },
        ],
      }}
      timezone="UTC"
      onFailure={vi.fn()}
    />,
  );
  expect(screen.getAllByRole("button", { name: /^Ciclo/ })).toHaveLength(4);
  expect(
    screen.getByRole("button", { name: "Ciclo 2: OK / lote aplicado" }),
  ).toHaveClass("cycle-p");
  fireEvent.focus(
    screen.getByRole("button", { name: "Dia 01/12/2026: Falhou" }),
  );
  expect(screen.getByRole("tooltip")).toHaveTextContent(
    "Dia ainda em atualização",
  );
  fireEvent.blur(
    screen.getByRole("button", { name: "Dia 01/12/2026: Falhou" }),
  );
  fireEvent.focus(
    screen.getByRole("button", { name: "Dia 30/11/2026: Sem dados" }),
  );
  expect(screen.getByRole("tooltip")).not.toHaveTextContent("0 linhas");
});

test.each(["applied", "rejected"] as const)(
  "hot %s populates daily activity without cycles and opens its proven batch",
  (status) => {
    const onFailure = vi.fn(),
      onBatch = vi.fn();
    render(
      <DeviceSyncTracks
        data={{
          ...developmentSync(),
          cycles: "",
          cycle_log: undefined,
          batches: [
            {
              id: "hot",
              type: "delta",
              received_at: at,
              window_from: "2026-12-01",
              window_to: "2026-12-01",
              rows: 2,
              status,
            },
          ],
        }}
        timezone="UTC"
        onFailure={onFailure}
        onBatch={onBatch}
      />,
    );
    fireEvent.focus(screen.getByRole("button", { name: /^Lote/ }));
    expect(screen.getByRole("tooltip")).toHaveTextContent(
      "Duração não informada",
    );
    expect(screen.getByRole("tooltip")).not.toHaveTextContent(
      "Horário não informado",
    );
    fireEvent.click(screen.getByRole("button", { name: /^Lote/ }));
    expect(onBatch).toHaveBeenCalledWith("hot");
    expect(onFailure).not.toHaveBeenCalled();
  },
);

test("does not associate a nearby failure or fabricate a batch ID", () => {
  const onFailure = vi.fn();
  render(
    <DeviceSyncTracks
      data={{
        ...developmentSync(),
        cycles: "f",
        cycle_log: [{ at, ms: 1200, result: "f" }],
        failures: [{ ...failure, at: "2026-12-01T11:59:59Z" }],
      }}
      timezone="America/Sao_Paulo"
      onFailure={onFailure}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^Ciclo/ }));
  expect(onFailure).toHaveBeenCalledWith({
    title: "Falha no ciclo",
    at,
    failure: undefined,
  });
});
test("history uses civil days, empty status and cold failure evidence only", () => {
  const onFailure = vi.fn();
  render(
    <DeviceSyncTracks
      data={{
        ...developmentSync(),
        cycles: "f",
        cycle_log: [{ at, ms: 1200, result: "f" }],
        history: { months_done: 7, months_target: 12, percent: 62 },
        history_days: [
          { day: "2026-11-30", at, rows: 0, result: "empty" },
          { day: "2026-12-01", at, rows: 3, result: "failed" },
        ],
        failures: [
          {
            ...failure,
            track: "cold",
            day: "2026-12-01",
            reason: "checksum_mismatch",
          },
        ],
      }}
      timezone="America/Sao_Paulo"
      onFailure={onFailure}
    />,
  );
  expect(screen.getByText("Histórico com erro")).toBeVisible();
  expect(
    screen.getByRole("button", {
      name: "Dia 30/11/2026: Dia conferido sem linhas",
    }),
  ).toHaveClass("cycle-a");
  fireEvent.mouseEnter(
    screen.getByRole("button", { name: "Dia 01/12/2026: Falhou" })
      .parentElement!,
  );
  expect(screen.getByRole("tooltip")).toHaveTextContent(
    "Conferência do dia não bateu",
  );
  fireEvent.click(
    screen.getByRole("button", { name: "Dia 01/12/2026: Falhou" }),
  );
  expect(onFailure.mock.calls[0][0].failure.track).toBe("cold");
  expect(screen.queryByText(/estimado|Tentativas/)).toBeNull();
});
test("completed history has no fictitious ETA", () => {
  render(
    <DeviceSyncTracks
      data={{
        ...developmentSync(),
        history: { months_done: 12, months_target: 12, percent: 100 },
      }}
      timezone="UTC"
      onFailure={vi.fn()}
    />,
  );
  expect(screen.getByText("Histórico concluído")).toBeVisible();
});
test.each([
  { cycle_log: [{ at, ms: -1, result: "p" as const }] },
  {
    history_days: [
      { day: "2026-02-30", at, rows: 0, result: "empty" as const },
    ],
  },
  { failures: Array(6).fill(failure) },
  {
    history_days: Array(41).fill({
      day: "2026-12-01",
      at,
      rows: 0,
      result: "empty",
    }),
  },
])("rejects malformed or unbounded telemetry %j", (patch) => {
  expect(() => checkSyncDetails({ ...developmentSync(), ...patch })).toThrow();
});
test("unknown reason text is never echoed", () => {
  expect(reasonLabel("Linha 3: dado privado")).toBe(
    "Motivo não detalhado pela central",
  );
});
test("accepts generation event outcomes and legacy windows", () => {
  expect(
    checkedDeviceBatch(
      {
        id: "id",
        window_from: "",
        window_to: "",
        rows: 0,
        created_at: at,
        status: "applied",
        events_truncated: false,
        events: [
          {
            at,
            stage: "cold",
            outcome: "applied",
            reason: "applied",
            ms: 0,
            scope: "generation",
          },
        ],
      },
      "id",
    ).status,
  ).toBe("applied");
});
