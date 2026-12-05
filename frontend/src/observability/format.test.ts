import { describe, expect, it } from "vitest";
import { delta, niceTicks } from "./format";

describe("niceTicks", () => {
  it("covers the maximum with round steps", () => {
    expect(niceTicks(87)).toEqual([0, 25, 50, 75, 100]);
    expect(niceTicks(4)).toEqual([0, 1, 2, 3, 4]);
    expect(niceTicks(0.3)).toEqual([0, 0.1, 0.2, 0.3]);
    expect(niceTicks(0)).toEqual([0, 1]);
  });
});

describe("delta", () => {
  it("is null without a previous value", () => {
    expect(delta(5, 0)).toBeNull();
    expect(delta(15, 10)).toBe(0.5);
  });
});
