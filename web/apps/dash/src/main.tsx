import React from "react";
import ReactDOM from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { LoginPage } from "./LoginPage";
const queryClient = new QueryClient();
// Demo is an explicit development-only profile, never a production fallback.
const Demo =
  import.meta.env.DEV && import.meta.env.VITE_DASH_DEMO === "true"
    ? React.lazy(() =>
        import("./App").then((module) => ({ default: module.App })),
      )
    : null;
const root = document.getElementById("root");
if (!root) throw new Error("Root element missing");
ReactDOM.createRoot(root).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      {Demo &&
      window.location.pathname !== "/login" &&
      !window.location.pathname.startsWith("/login/") ? (
        <React.Suspense
          fallback={<p role="status">Preparando demonstração…</p>}
        >
          <Demo />
        </React.Suspense>
      ) : (
        <LoginPage />
      )}
    </QueryClientProvider>
  </React.StrictMode>,
);
