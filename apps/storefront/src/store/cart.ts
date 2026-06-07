// Zustand owns ONLY client/UI state. Server data (products, orders) lives in
// TanStack Query, never here. The cart is local until checkout creates a session.
import { create } from "zustand";
import { persist } from "zustand/middleware";

export interface CartLine {
  skuId: string;
  title: string;
  priceAmount: number;
  currency: string;
  qty: number;
  image?: string;
  slug?: string;
}

interface CartState {
  lines: CartLine[];
  add: (line: CartLine) => void;
  remove: (skuId: string) => void;
  setQty: (skuId: string, qty: number) => void;
  clear: () => void;
  count: () => number;
  subtotal: () => number;
}

export const useCart = create<CartState>()(
  persist(
    (set, get) => ({
      lines: [],
      add: (line) =>
        set((s) => {
          const existing = s.lines.find((l) => l.skuId === line.skuId);
          return existing
            ? { lines: s.lines.map((l) => (l.skuId === line.skuId ? { ...l, qty: l.qty + line.qty } : l)) }
            : { lines: [...s.lines, line] };
        }),
      remove: (skuId) => set((s) => ({ lines: s.lines.filter((l) => l.skuId !== skuId) })),
      setQty: (skuId, qty) =>
        set((s) => ({ lines: s.lines.map((l) => (l.skuId === skuId ? { ...l, qty: Math.max(1, qty) } : l)) })),
      clear: () => set({ lines: [] }),
      count: () => get().lines.reduce((n, l) => n + l.qty, 0),
      subtotal: () => get().lines.reduce((n, l) => n + l.priceAmount * l.qty, 0),
    }),
    { name: "atlas-cart" },
  ),
);
