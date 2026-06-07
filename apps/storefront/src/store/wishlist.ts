import { create } from "zustand";
import { persist } from "zustand/middleware";

export interface WishlistItem {
  slug: string;
  title: string;
  image?: string;
  priceAmount?: number;
  currency?: string;
}

interface WishlistState {
  items: WishlistItem[];
  add: (item: WishlistItem) => void;
  remove: (slug: string) => void;
  toggle: (item: WishlistItem) => void;
  clear: () => void;
  has: (slug: string) => boolean;
}

export const useWishlist = create<WishlistState>()(
  persist(
    (set, get) => ({
      items: [],
      add: (item) =>
        set((state) => ({
          items: state.items.some((saved) => saved.slug === item.slug)
            ? state.items
            : [...state.items, item],
        })),
      remove: (slug) =>
        set((state) => ({ items: state.items.filter((item) => item.slug !== slug) })),
      toggle: (item) => {
        if (get().has(item.slug)) {
          get().remove(item.slug);
          return;
        }
        get().add(item);
      },
      clear: () => set({ items: [] }),
      has: (slug) => get().items.some((item) => item.slug === slug),
    }),
    { name: "atlas-wishlist" },
  ),
);
