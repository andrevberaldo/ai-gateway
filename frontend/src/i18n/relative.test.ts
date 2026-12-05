import { describe, expect, it } from "vitest";
import { relativeTime } from "./relative";

const NOW = Date.parse("2026-01-10T12:00:00Z");
const ago = (s: number) => new Date(NOW - s * 1000).toISOString();

describe("relativeTime", () => {
  it("picks the largest whole unit", () => {
    expect(relativeTime(ago(10), "en", NOW)).toBe("now");
    expect(relativeTime(ago(5 * 60), "en", NOW)).toBe("5 minutes ago");
    expect(relativeTime(ago(3 * 3600), "en", NOW)).toBe("3 hours ago");
    expect(relativeTime(ago(-2 * 86400), "en", NOW)).toBe("in 2 days");
  });

  it("follows the language", () => {
    expect(relativeTime(ago(5 * 60), "pt-BR", NOW)).toBe("há 5 minutos");
  });
});
