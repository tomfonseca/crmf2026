import type { ReactNode } from "react";
import { Icon } from "./components";

/** No notification feed is exposed by the current API. Never invent a count. */
export function Notifications({
  icon = <Icon name="bell" />,
}: {
  icon?: ReactNode;
}) {
  return (
    <details
      className="ds-notifications"
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.currentTarget.open = false;
          event.currentTarget.querySelector("summary")?.focus();
        }
      }}
    >
      <summary role="button" aria-label="Notificações" title="Notificações">
        {icon}
      </summary>
      <div className="ds-notifications-panel">
        <strong>Notificações</strong>
        <p>Indisponível</p>
        <p>
          O serviço de notificações ainda não está disponível. Nenhuma contagem
          é presumida.
        </p>
      </div>
    </details>
  );
}
