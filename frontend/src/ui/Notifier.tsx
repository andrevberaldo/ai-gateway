import { createContext, useCallback, useContext, useState, type ReactNode } from "react";
import { Alert, Snackbar, type AlertColor } from "@mui/material";

type Notify = (message: string, severity?: AlertColor) => void;
const NotifyContext = createContext<Notify>(() => {});

// Lets code outside React (the query client's mutation cache) show a toast.
let external: Notify = () => {};
export const notify: Notify = (message, severity) => external(message, severity);

/** Snackbar for action results and errors; one at a time, newest wins. */
export function NotifyProvider({ children }: { children: ReactNode }) {
  const [toast, setToast] = useState<{ key: number; message: string; severity: AlertColor } | null>(null);
  const show = useCallback<Notify>((message, severity = "info") => {
    setToast({ key: Date.now(), message, severity });
  }, []);
  external = show;
  return (
    <NotifyContext.Provider value={show}>
      {children}
      <Snackbar
        key={toast?.key}
        open={toast !== null}
        autoHideDuration={toast?.severity === "error" ? 8000 : 4000}
        onClose={(_, reason) => reason !== "clickaway" && setToast(null)}
        anchorOrigin={{ vertical: "bottom", horizontal: "center" }}
      >
        {toast ? (
          <Alert severity={toast.severity} variant="filled" onClose={() => setToast(null)} sx={{ width: "100%" }}>
            {toast.message}
          </Alert>
        ) : undefined}
      </Snackbar>
    </NotifyContext.Provider>
  );
}

export const useNotify = () => useContext(NotifyContext);
