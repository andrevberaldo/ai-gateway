import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { MutationCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import "@xyflow/react/dist/style.css";
import "./styles.css";
import "./i18n";
import { App } from "./App";
import { errorMessage } from "./i18n/format";
import { AppThemeProvider } from "./theme/AppThemeProvider";
import { DialogProvider, NotifyProvider, notify } from "./ui";

const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 5_000, refetchOnWindowFocus: false } },
  // Every failed action (create, update, delete) shows its error as a toast.
  mutationCache: new MutationCache({ onError: (err) => notify(errorMessage(err), "error") }),
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <AppThemeProvider>
      <NotifyProvider>
        <DialogProvider>
          <QueryClientProvider client={queryClient}>
            <BrowserRouter>
              <App />
            </BrowserRouter>
          </QueryClientProvider>
        </DialogProvider>
      </NotifyProvider>
    </AppThemeProvider>
  </StrictMode>,
);
