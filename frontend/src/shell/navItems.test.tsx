import { describe, expect, it } from "vitest";
import type { User } from "../api";
import { activeItem, visibleItems } from "./navItems";

const user = (role: User["role"]): User => ({ id: "1", email: "a@b.c", handle: "a", role, created_at: "" });

describe("navigation items", () => {
  it("hides admin-only sections from regular users", () => {
    const keys = visibleItems(user("user")).map((i) => i.key);
    expect(keys).not.toContain("tokens");
    expect(keys).not.toContain("users");
    expect(visibleItems(user("admin")).map((i) => i.key)).toContain("users");
  });

  it("matches nested paths to their section", () => {
    const items = visibleItems(user("admin"));
    expect(activeItem("/services/123", items)?.key).toBe("services");
    expect(activeItem("/calls", items)?.key).toBe("calls");
    expect(activeItem("/servicesx", items)).toBeUndefined();
  });
});
