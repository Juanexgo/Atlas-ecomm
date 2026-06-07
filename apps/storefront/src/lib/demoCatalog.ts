import type { Product } from "@atlas/types";

const DEMO_PRODUCTS: Product[] = [
  product("demo-atlas-merino-tee", "Atlas Merino Tee", "atlas-merino-tee", "A soft merino staple with an easy everyday fit.", "apparel", "https://images.unsplash.com/photo-1521572163474-6864f9cf17ab?auto=format&fit=crop&w=900&q=85", 59000, 120, 4.8),
  product("demo-atlas-tech-hoodie", "Atlas Tech Hoodie", "atlas-tech-hoodie", "A comfortable midweight layer for cool mornings and late nights.", "apparel", "https://images.unsplash.com/photo-1556821840-3a63f95609a7?auto=format&fit=crop&w=900&q=85", 129000, 60, 4.9, 154800),
  product("demo-atlas-everyday-pant", "Atlas Everyday Pant", "atlas-everyday-pant", "Clean-lined trousers built to move from workday to weekend.", "apparel", "https://images.unsplash.com/photo-1506629905607-d9c297d91e42?auto=format&fit=crop&w=900&q=85", 99000, 8, 4.7),
  product("demo-atlas-field-jacket", "Atlas Field Jacket", "atlas-field-jacket", "A dependable overshirt-jacket with room to layer when the weather turns.", "apparel", "https://images.unsplash.com/photo-1591047139829-d91aecb6caea?auto=format&fit=crop&w=900&q=85", 219000, 25, 4.9, 262800),
  product("demo-atlas-knit-cap", "Atlas Knit Cap", "atlas-knit-cap", "A ribbed knit staple for cold commutes, trail mornings, and everything between.", "accessories", "https://images.unsplash.com/photo-1521369909029-2afed882baee?auto=format&fit=crop&w=900&q=85", 29000, 4, 4.6),
  product("demo-canvas-weekender", "Canvas Weekender", "canvas-weekender", "A roomy carryall for quick escapes and organized everyday hauling.", "accessories", "https://images.unsplash.com/photo-1553062407-98eeb64c6a62?auto=format&fit=crop&w=900&q=85", 84000, 34, 4.8),
  product("demo-trail-runner", "Trail Runner", "trail-runner", "Lightweight trainers with dependable grip from pavement to path.", "footwear", "https://images.unsplash.com/photo-1542291026-7eec264c27ff?auto=format&fit=crop&w=900&q=85", 118000, 42, 4.5),
  product("demo-halo-table-lamp", "Halo Table Lamp", "halo-table-lamp", "Warm, focused light with a compact silhouette for desks and nightstands.", "home", "https://images.unsplash.com/photo-1507473885765-e6ed057f782c?auto=format&fit=crop&w=900&q=85", 76000, 18, 4.7),
  product("demo-stoneware-mug-set", "Stoneware Mug Set", "stoneware-mug-set", "Four hand-finished mugs that make the morning ritual feel a little better.", "home", "https://images.unsplash.com/photo-1514228742587-6b1558fcca3d?auto=format&fit=crop&w=900&q=85", 42000, 55, 4.9),
  product("demo-everyday-headphones", "Everyday Headphones", "everyday-headphones", "Comfortable wireless listening with clear sound and all-day battery.", "electronics", "https://images.unsplash.com/photo-1505740420928-5e560c06d30e?auto=format&fit=crop&w=900&q=85", 149000, 29, 4.6),
  product("demo-minimal-desk-clock", "Minimal Desk Clock", "minimal-desk-clock", "A quiet, compact timepiece that keeps your workspace grounded.", "electronics", "https://images.unsplash.com/photo-1508685096489-7aacd43bd3b1?auto=format&fit=crop&w=900&q=85", 68000, 16, 4.4),
  product("demo-botanical-face-oil", "Botanical Face Oil", "botanical-face-oil", "A lightweight daily blend designed to soften and replenish.", "beauty", "https://images.unsplash.com/photo-1608248543803-ba4f8c70ae0b?auto=format&fit=crop&w=900&q=85", 36000, 70, 4.7),
  product("demo-insulated-field-bottle", "Insulated Field Bottle", "insulated-field-bottle", "A sturdy vacuum bottle that keeps drinks cold through the long haul.", "outdoors", "https://images.unsplash.com/photo-1602143407151-7111542de6e8?auto=format&fit=crop&w=900&q=85", 32000, 90, 4.8),
  product("demo-packable-camp-blanket", "Packable Camp Blanket", "packable-camp-blanket", "A warm, durable blanket for road trips, park days, and evenings outside.", "outdoors", "https://images.unsplash.com/photo-1504851149312-7a075b496cc7?auto=format&fit=crop&w=900&q=85", 72000, 24, 4.5),
];

export function demoProducts(params: { q?: string; category?: string; page?: number } = {}) {
  const page = params.page ?? 1;
  const perPage = 12;
  const q = params.q?.trim().toLowerCase();
  const filtered = DEMO_PRODUCTS.filter((item) => {
    const matchesCategory = !params.category || item.category === params.category;
    const matchesQuery =
      !q ||
      item.title.toLowerCase().includes(q) ||
      item.description.toLowerCase().includes(q) ||
      item.category?.toLowerCase().includes(q);
    return matchesCategory && matchesQuery;
  });
  const start = (page - 1) * perPage;
  return {
    items: filtered.slice(start, start + perPage),
    page: { total: filtered.length, page, per_page: perPage },
  };
}

export function demoProduct(slug: string) {
  const found = DEMO_PRODUCTS.find((item) => item.slug === slug);
  if (!found) {
    throw new Error("Product not found");
  }
  return found;
}

function product(
  id: string,
  title: string,
  slug: string,
  description: string,
  category: string,
  image: string,
  amount: number,
  available: number,
  rating: number,
  compareAt?: number,
): Product {
  return {
    id,
    title,
    slug,
    description,
    brand: "Atlas",
    category,
    images: [image],
    rating,
    variants: [
      {
        id: `${id}-variant`,
        title: "Default",
        attributes: {},
        skus: [
          {
            id: `${id}-sku`,
            code: `ATL-${slug}-STD`,
            price: { amount, currency: "MXN" },
            compare_at: compareAt ? { amount: compareAt, currency: "MXN" } : null,
            available,
          },
        ],
      },
    ],
  };
}
