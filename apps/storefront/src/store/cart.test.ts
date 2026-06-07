import { describe, it, expect, beforeEach } from "vitest";
import { useCart } from "./cart";

const line = (skuId: string, qty = 1) => ({
  skuId, title: "Tee", priceAmount: 5900, currency: "USD", qty,
});

describe("cart store", () => {
  beforeEach(() => useCart.getState().clear());

  it("adds and merges quantities for the same sku", () => {
    const { add } = useCart.getState();
    add(line("sku-1", 1));
    add(line("sku-1", 2));
    expect(useCart.getState().lines).toHaveLength(1);
    expect(useCart.getState().lines[0]!.qty).toBe(3);
  });

  it("computes count and subtotal", () => {
    const { add } = useCart.getState();
    add(line("sku-1", 2)); // 2 * 5900
    add(line("sku-2", 1)); // 1 * 5900
    expect(useCart.getState().count()).toBe(3);
    expect(useCart.getState().subtotal()).toBe(3 * 5900);
  });

  it("setQty floors at 1 and remove deletes the line", () => {
    const { add, setQty, remove } = useCart.getState();
    add(line("sku-1", 5));
    setQty("sku-1", 0);
    expect(useCart.getState().lines[0]!.qty).toBe(1);
    remove("sku-1");
    expect(useCart.getState().lines).toHaveLength(0);
  });
});
