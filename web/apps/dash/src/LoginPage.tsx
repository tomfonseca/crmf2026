import { useCallback, useState } from "react";
import {
  AuthPortal,
  createAuthClient,
  useAuthTheme,
  useScope,
} from "@crmf/auth";
import { createDashClient } from "./live-client";
import { createTodayClient } from "./today-client";
import { createOverviewClient } from "./overview-client";
import { createUsersClient } from "./users-client";
import { LiveDashboard } from "./LiveDashboard";
import loginCover from "./assets/login-cover.webp";

function configuredClients() {
  try {
    const base = import.meta.env.VITE_API_BASE_URL ?? "http://localhost:8080";
    return {
      auth: createAuthClient(base, "tenant", import.meta.env.DEV),
      dash: createDashClient(base, import.meta.env.DEV),
      today: createTodayClient(base, import.meta.env.DEV),
      overview: createOverviewClient(base, import.meta.env.DEV),
      users: createUsersClient(base, import.meta.env.DEV),
    };
  } catch {
    return null;
  }
}
const clients = configuredClients();
function Workspace(props: React.ComponentProps<typeof LiveDashboard>) {
  const scope = useScope();
  return (
    <LiveDashboard key={`${scope.user_id}:${scope.tenant_id}`} {...props} />
  );
}
export function LoginPage() {
  const [epoch, setEpoch] = useState(0),
    [theme, toggleTheme] = useAuthTheme();
  const expire = useCallback(() => setEpoch((value) => value + 1), []);
  return clients ? (
    <AuthPortal
      key={epoch}
      client={clients.auth}
      realm="tenant"
      title="Acesso CRMF"
      loginCover={{
        src: loginCover,
        alt: "Fachada de farmácia com atendimento ao cliente",
      }}
      theme={theme}
      onThemeChange={toggleTheme}
      renderWorkspace={(actions) => (
        <Workspace
          client={clients.dash}
          today={clients.today}
          overview={clients.overview}
          users={clients.users}
          actions={actions}
          theme={theme}
          toggleTheme={toggleTheme}
          onExpired={expire}
        />
      )}
    />
  ) : (
    <main>
      <h1>Acesso CRMF</h1>
      <p role="alert">
        Configure um endereço HTTPS válido para a API de autenticação.
      </p>
    </main>
  );
}
