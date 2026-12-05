import { describe, expect, it } from "vitest";
import en from "../locales/en.json";
import ptBR from "../locales/pt-BR.json";
import { toSupported } from "./languages";

const keys = (obj: object, prefix = ""): string[] =>
  Object.entries(obj).flatMap(([k, v]) =>
    v && typeof v === "object" ? keys(v as object, `${prefix}${k}.`) : [`${prefix}${k}`],
  );

describe("locales", () => {
  it("en and pt-BR have exactly the same keys", () => {
    expect(keys(ptBR).sort()).toEqual(keys(en).sort());
  });

  it("has no empty translations", () => {
    const empty = (obj: object) =>
      keys(obj).filter((k) => k.split(".").reduce<any>((o, p) => o[p], obj) === "");
    expect(empty(en)).toEqual([]);
    expect(empty(ptBR)).toEqual([]);
  });
});

describe("toSupported", () => {
  it("maps Portuguese variants to pt-BR and everything else to English", () => {
    expect(toSupported("pt-BR")).toBe("pt-BR");
    expect(toSupported("pt-PT")).toBe("pt-BR");
    expect(toSupported("pt")).toBe("pt-BR");
    expect(toSupported("en-US")).toBe("en");
    expect(toSupported("fr")).toBe("en");
    expect(toSupported(undefined)).toBe("en");
  });
});
