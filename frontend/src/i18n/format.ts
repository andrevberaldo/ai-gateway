import i18n from "./index";
import { ApiError } from "../api";
import { relativeTime } from "./relative";

/** Formats an ISO date and time in the current language. */
export function formatDateTime(iso: string): string {
  return new Intl.DateTimeFormat(i18n.language, { dateStyle: "short", timeStyle: "medium" }).format(new Date(iso));
}

// Codes whose message carries a useful detail (validation text from the API),
// shown after the translated title.
const WITH_DETAIL = new Set(["bad_request", "conflict", "refresh_failed", "invalid_descriptor"]);

/** Translates an API error by its code, falling back to the server message. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    const key = `errors.${err.code}`;
    if (i18n.exists(key)) {
      const title = i18n.t(key as "errors.generic");
      return WITH_DETAIL.has(err.code) && err.message ? `${title}: ${err.message}` : title;
    }
    return err.message || i18n.t("errors.generic");
  }
  return err instanceof Error && err.message ? err.message : i18n.t("errors.generic");
}

/** "3 minutes ago", "in 2 days", "now", in the current language. */
export function formatRelative(iso: string, now: number = Date.now()): string {
  return relativeTime(iso, i18n.language, now);
}
