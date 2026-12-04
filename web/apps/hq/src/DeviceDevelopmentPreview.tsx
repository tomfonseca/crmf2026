import { useState } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useAuthTheme } from "@crmf/auth";
import { Shell } from "./Shell";
import { DeviceWorkspace } from "./DeviceWorkspace";
import {
  createDevelopmentDevices,
  developmentDevice,
  developmentStore,
} from "./device-development";
import "./hq.css";
import "./plans.css";
import "./networks.css";
import "./qg-layout.css";
export default function DeviceDevelopmentPreview() {
  const screen = new URLSearchParams(window.location.search).get("screen");
  const [route, setRoute] = useState(
    screen === "detail"
      ? `/devices/${developmentStore.id}/${developmentDevice.id}`
      : screen === "new"
        ? `/devices/new?tenant_id=${developmentStore.tenant_id}`
        : "/devices",
  );
  const [clients] = useState(createDevelopmentDevices);
  const [cache] = useState(
    () =>
      new QueryClient({
        defaultOptions: { queries: { retry: false, gcTime: 0 } },
      }),
  );
  const [theme, toggleTheme] = useAuthTheme();
  return (
    <QueryClientProvider client={cache}>
      <div className="dashboard auth-app" data-theme={theme}>
        <Shell
          path="/devices"
          navigate={setRoute}
          theme={theme}
          toggleTheme={toggleTheme}
          support={false}
        >
          <DeviceWorkspace
            key={route}
            route={route}
            {...clients}
            canWrite
            navigate={setRoute}
            onExpired={() => {}}
          />
        </Shell>
      </div>
    </QueryClientProvider>
  );
}
