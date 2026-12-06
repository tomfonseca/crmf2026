import { Fragment, type ReactNode } from "react";
import type { DeviceRegistration } from "./device-setup-client";

const missing = "Não informado";
function capacity(bytes: number | null | undefined) {
  if (bytes == null) return missing;
  if (bytes === 0) return "0 B";
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  const index = Math.min(
    Math.floor(Math.log(bytes) / Math.log(1024)),
    units.length - 1,
  );
  return `${new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 2 }).format(bytes / 1024 ** index)} ${units[index]}`;
}
export function DeviceHardware({
  device,
  timezone,
  expanded = false,
  compact = false,
  spoolVolume,
}: {
  device: DeviceRegistration;
  timezone: string;
  expanded?: boolean;
  compact?: boolean;
  spoolVolume?: string;
}) {
  const inventory = device.inventory;
  const spool = inventory?.volumes?.find((v) => v.unit === spoolVolume);
  function fields(rows: [string, ReactNode][]) {
    return rows
      .filter(([, value]) => !compact || value !== missing)
      .map(([label, value]) => (
        <Fragment key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </Fragment>
      ));
  }
  return (
    <section
      className="device-hardware"
      aria-label="Informações do agente e servidor"
    >
      <dl>
        {fields([
          ["Versão do agente", device.agent_version ?? missing],
          [
            "Último contato confirmado",
            device.last_contact_at
              ? new Date(device.last_contact_at).toLocaleString("pt-BR", {
                  timeZone: timezone,
                })
              : missing,
          ],
        ])}
      </dl>
      {compact && inventory && (
        <dl>
          {fields([
            [
              "Sistema",
              inventory.os
                ? `${inventory.os.name} · ${inventory.os.version} · ${inventory.os.architecture}`
                : missing,
            ],
            ["Memória", capacity(inventory.memory_bytes)],
            ["Processador", inventory.processor?.model ?? missing],
          ])}
        </dl>
      )}
      <p className={compact ? "device-note" : undefined}>
        Contato e inventário são informações operacionais; não confirmam coleta
        nem processamento de vendas.
      </p>
      {(!compact || spool) && (
        <p>
          Disco do spool:{" "}
          {spool
            ? `${spool.unit} · ${capacity(spool.free_bytes)} livres de ${capacity(spool.total_bytes)}`
            : missing}
        </p>
      )}
      {spool && spool.free_bytes / spool.total_bytes < 0.1 && (
        <p className="qg-banner warn" role="alert">
          {Math.floor((100 * spool.free_bytes) / spool.total_bytes)}% livre no
          disco do spool.
        </p>
      )}
      {!inventory ? (
        !compact && <p>Inventário do servidor ainda não informado.</p>
      ) : (
        <details open={expanded}>
          <summary>
            {compact
              ? "Ver inventário completo do servidor"
              : "Inventário do servidor"}
          </summary>
          <dl>
            {fields([
              [
                "Sistema operacional",
                inventory.os
                  ? `${inventory.os.name} · ${inventory.os.version}`
                  : missing,
              ],
              [
                "Arquitetura do sistema",
                inventory.os
                  ? inventory.os.architecture === "amd64"
                    ? "64 bits"
                    : "32 bits"
                  : missing,
              ],
              ["Processador", inventory.processor?.model ?? missing],
              [
                "Núcleos físicos",
                inventory.processor?.physical_cores ?? missing,
              ],
              [
                "Processadores lógicos",
                inventory.processor?.logical_processors ?? missing,
              ],
              ["Memória RAM instalada", capacity(inventory.memory_bytes)],
            ])}
          </dl>
          {inventory.volumes === null ? (
            !compact && <p>Capacidade das unidades locais não informada.</p>
          ) : inventory.volumes.length === 0 ? (
            <p>Nenhuma unidade local montada informada.</p>
          ) : (
            <div
              className="devices-table-scroll"
              role="region"
              aria-label="Capacidade das unidades locais"
              tabIndex={0}
            >
              <table className="devices-table">
                <thead>
                  <tr>
                    <th>Unidade</th>
                    <th>Total</th>
                    <th>Ocupado</th>
                    <th>Livre</th>
                  </tr>
                </thead>
                <tbody>
                  {inventory.volumes.map((volume) => (
                    <tr key={volume.unit}>
                      <th scope="row">{volume.unit}</th>
                      <td>{capacity(volume.total_bytes)}</td>
                      <td>{capacity(volume.used_bytes)}</td>
                      <td>{capacity(volume.free_bytes)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </details>
      )}
    </section>
  );
}
