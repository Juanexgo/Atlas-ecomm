import { describe, it, expect } from "vitest";
import { formatMoney, clamp, cn } from "./index";

describe("formatMoney", () => {
  it("formats minor units as currency", () => {
    expect(formatMoney({ amount: 12999, currency: "USD" })).toBe("$129.99");
  });
});

describe("clamp", () => {
  it("bounds values", () => {
    expect(clamp(5, 0, 3)).toBe(3);
    expect(clamp(-1, 0, 3)).toBe(0);
  });
});

describe("cn", () => {
  it("drops falsy", () => {
    expect(cn("a", false, "b", null)).toBe("a b");
  });
});
