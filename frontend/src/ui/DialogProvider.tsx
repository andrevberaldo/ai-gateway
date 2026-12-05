import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from "react";
import { Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, TextField } from "@mui/material";
import { useTranslation } from "react-i18next";

interface ConfirmOptions {
  title: string;
  message?: string;
  confirmLabel?: string;
  danger?: boolean;
}
interface PromptOptions {
  title: string;
  label: string;
  initial?: string;
  confirmLabel?: string;
}
type State =
  | ({ kind: "confirm" } & ConfirmOptions)
  | ({ kind: "prompt" } & PromptOptions)
  | null;

interface DialogApi {
  confirm: (o: ConfirmOptions) => Promise<boolean>;
  prompt: (o: PromptOptions) => Promise<string | null>;
}

const DialogContext = createContext<DialogApi | null>(null);

/** Replaces window.confirm and window.prompt with themed, translated dialogs. */
export function DialogProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [state, setState] = useState<State>(null);
  const [value, setValue] = useState("");
  const resolver = useRef<(v: boolean | string | null) => void>(() => {});

  const close = (result: boolean | string | null) => {
    resolver.current(result);
    setState(null);
  };
  const confirm = useCallback(
    (o: ConfirmOptions) =>
      new Promise<boolean>((resolve) => {
        resolver.current = (v) => resolve(v === true);
        setState({ kind: "confirm", ...o });
      }),
    [],
  );
  const prompt = useCallback(
    (o: PromptOptions) =>
      new Promise<string | null>((resolve) => {
        resolver.current = (v) => resolve(typeof v === "string" ? v : null);
        setValue(o.initial ?? "");
        setState({ kind: "prompt", ...o });
      }),
    [],
  );

  const cancelValue = state?.kind === "prompt" ? null : false;
  return (
    <DialogContext.Provider value={{ confirm, prompt }}>
      {children}
      <Dialog open={state !== null} onClose={() => close(cancelValue)}>
        {state && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              close(state.kind === "prompt" ? value.trim() : true);
            }}
          >
            <DialogTitle>{state.title}</DialogTitle>
            <DialogContent>
              {state.kind === "confirm" && state.message && <DialogContentText>{state.message}</DialogContentText>}
              {state.kind === "prompt" && (
                <TextField
                  autoFocus
                  fullWidth
                  margin="dense"
                  label={state.label}
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                />
              )}
            </DialogContent>
            <DialogActions>
              <Button onClick={() => close(cancelValue)}>{t("common.cancel")}</Button>
              <Button
                type="submit"
                variant="contained"
                color={state.kind === "confirm" && state.danger ? "error" : "primary"}
                disabled={state.kind === "prompt" && !value.trim()}
              >
                {state.confirmLabel ?? t("common.confirm")}
              </Button>
            </DialogActions>
          </form>
        )}
      </Dialog>
    </DialogContext.Provider>
  );
}

export function useDialogs(): DialogApi {
  const ctx = useContext(DialogContext);
  if (!ctx) throw new Error("useDialogs must be used inside DialogProvider");
  return ctx;
}
