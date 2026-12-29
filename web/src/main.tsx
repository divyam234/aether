import React from "react";
import ReactDOM from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { Toaster } from "sonner";
import { queryClient } from "./api/queryClient";
import {
  getInitialDesktopRoute,
  initDesktopRuntime,
  isOxreactDesktop,
} from "./api/origin";
import "./styles/tokens.css";
import { router } from "./router";

const rootEl = document.getElementById("root");
if (!rootEl) {
  throw new Error("Root element #root not found");
}

function mountApp() {
  ReactDOM.createRoot(rootEl!).render(
    <React.StrictMode>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} context={{ queryClient }} />
        <Toaster
          theme="dark"
          position="bottom-right"
          duration={2600}
          mobileOffset={{ bottom: 84, left: 12, right: 12 }}
          toastOptions={{
            style: {
              background: "var(--aether-toast-bg)",
              backdropFilter: "blur(24px) saturate(180%)",
              WebkitBackdropFilter: "blur(24px) saturate(180%)",
              border: "1px solid var(--color-line-strong)",
              boxShadow: "var(--shadow-toast)",
              borderRadius: "16px",
              color: "var(--color-ink)",
              fontSize: "12px",
            },
          }}
        />
      </QueryClientProvider>
    </React.StrictMode>,
  );
}

if (isOxreactDesktop()) {
  void initDesktopRuntime().then(() => {
    const initialRoute = getInitialDesktopRoute();
    if (initialRoute && window.location.pathname !== initialRoute) {
      void router.navigate({ href: initialRoute, replace: true });
    }
    mountApp();
  });
} else {
  mountApp();
}
