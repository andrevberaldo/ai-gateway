export const LANGUAGES = ["en", "pt-BR"] as const;
export type Language = (typeof LANGUAGES)[number];

/** Maps any detected tag to a supported language; anything else falls back to English. */
export function toSupported(tag: string | undefined): Language {
  return tag?.toLowerCase().startsWith("pt") ? "pt-BR" : "en";
}
