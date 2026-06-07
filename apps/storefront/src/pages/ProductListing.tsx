import { useEffect, useMemo, useState } from "react";
import { useQuery, keepPreviousData } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Link, useSearch } from "@tanstack/react-router";
import { Button, Card, Input, Badge, Skeleton, EmptyState } from "@atlas/ui";
import { formatMoney, cn } from "@atlas/utils";
import type { Product, Sku } from "@atlas/types";
import { api } from "../lib/api";
import { useCart } from "../store/cart";
import { useWishlist } from "../store/wishlist";
import { ProductImage } from "../components/ProductImage";

const CATEGORIES = [
  { label: "All", value: undefined as string | undefined },
  { label: "Apparel", value: "apparel" },
  { label: "Footwear", value: "footwear" },
  { label: "Accessories", value: "accessories" },
  { label: "Home", value: "home" },
  { label: "Electronics", value: "electronics" },
  { label: "Beauty", value: "beauty" },
  { label: "Outdoors", value: "outdoors" },
];

function firstSku(p: Product) {
  return p.variants[0]?.skus[0];
}

function isOnSale(sku?: Sku) {
  return !!sku?.compare_at && sku.compare_at.amount > sku.price.amount;
}

function supportsInstallments(sku?: Sku) {
  return sku?.price.currency === "MXN";
}

function ProductCard({ product }: { product: Product }) {
  const add = useCart((s) => s.add);
  const toggleSaved = useWishlist((s) => s.toggle);
  const saved = useWishlist((s) => s.has(product.slug));
  const sku = firstSku(product);
  const inStock = !!sku && sku.available > 0;
  const onSale = isOnSale(sku);

  return (
    <motion.div
      layout
      initial={{ opacity: 0, y: 10 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.25 }}
      className="group relative"
    >
      <Card className="flex h-full flex-col gap-3 overflow-hidden rounded-2xl border-transparent bg-transparent p-0 shadow-none">
        <Link to={`/products/${product.slug}`} className="block">
          <div className="relative aspect-[4/5] overflow-hidden rounded-2xl bg-muted">
            <ProductImage
              src={product.images[0]}
              alt={product.title}
              className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
            />
            {!inStock && (
              <span className="absolute left-2 top-2">
                <Badge tone="danger">Sold out</Badge>
              </span>
            )}
            {inStock && onSale && (
              <span className="absolute left-2 top-2">
                <Badge tone="success">Sale</Badge>
              </span>
            )}
          </div>
        </Link>

        <button
          type="button"
          className={cn(
            "absolute right-3 top-3 flex h-9 w-9 items-center justify-center rounded-full bg-background/85 text-foreground shadow-sm backdrop-blur transition hover:scale-105",
            saved && "bg-foreground text-background",
          )}
          aria-label={saved ? `Remove ${product.title} from wishlist` : `Save ${product.title} to wishlist`}
          onClick={() =>
            toggleSaved({
              slug: product.slug,
              title: product.title,
              image: product.images[0],
              priceAmount: sku?.price.amount,
              currency: sku?.price.currency,
            })
          }
        >
          <HeartIcon filled={saved} />
        </button>

        <div className="flex flex-1 flex-col gap-1 px-1">
          <Link to={`/products/${product.slug}`} className="block">
            <h3 className="font-semibold leading-tight text-foreground hover:underline">
              {product.title}
            </h3>
          </Link>
          {product.brand && (
            <p className="text-xs text-muted-foreground">{product.brand}</p>
          )}
          <div className="mt-auto flex items-center justify-between pt-2">
            {sku ? (
              <div>
                <div className="flex items-baseline gap-2">
                  <span className="text-sm font-medium text-foreground">
                    {formatMoney(sku.price)}
                  </span>
                  {onSale && (
                    <span className="text-xs text-muted-foreground line-through">
                      {formatMoney(sku.compare_at!)}
                    </span>
                  )}
                </div>
                {supportsInstallments(sku) && (
                  <p className="mt-1 text-xs font-medium text-primary">
                    Hasta 12 MSI desde {formatMoney({ amount: Math.ceil(sku.price.amount / 12), currency: sku.price.currency })}
                  </p>
                )}
              </div>
            ) : (
              <span className="text-sm text-muted-foreground">Unavailable</span>
            )}
            {typeof product.rating === "number" && (
              <span className="text-xs text-warning">★ {product.rating.toFixed(1)}</span>
            )}
          </div>
        </div>

        <div className="px-1 opacity-100 transition-all duration-200 sm:pointer-events-none sm:translate-y-1 sm:opacity-0 sm:group-hover:pointer-events-auto sm:group-hover:translate-y-0 sm:group-hover:opacity-100 sm:focus-within:pointer-events-auto sm:focus-within:translate-y-0 sm:focus-within:opacity-100">
          <Button
            size="sm"
            className="w-full rounded-full"
            disabled={!inStock}
            onClick={() =>
              sku &&
              add({
                skuId: sku.id,
                title: product.title,
                priceAmount: sku.price.amount,
                currency: sku.price.currency,
                qty: 1,
                image: product.images[0],
                slug: product.slug,
              })
            }
          >
            {inStock ? "Add to cart" : "Sold out"}
          </Button>
        </div>
      </Card>
    </motion.div>
  );
}

export function ProductListingPage() {
  const params = useSearch({ from: "/products" });

  const [q, setQ] = useState(params.q ?? "");
  const [query, setQuery] = useState(params.q ?? "");
  const [category, setCategory] = useState<string | undefined>(params.category);
  const [page, setPage] = useState(1);

  useEffect(() => {
    setCategory(params.category);
    setPage(1);
  }, [params.category]);

  // Debounce the search input into the active query.
  useEffect(() => {
    const t = setTimeout(() => {
      setQuery(q.trim());
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [q]);

  const { data, isLoading, isError, error, isFetching, refetch } = useQuery({
    queryKey: ["products", { q: query || undefined, category, page }],
    queryFn: () => api.products({ q: query || undefined, category, page }),
    placeholderData: keepPreviousData,
  });

  const meta = data?.page;
  const totalPages = useMemo(
    () => (meta ? Math.max(1, Math.ceil(meta.total / meta.per_page)) : 1),
    [meta],
  );

  return (
    <div className="space-y-9">
      <section className="rounded-3xl bg-muted/60 px-6 py-10 sm:px-10">
        <p className="text-xs font-bold uppercase tracking-[0.2em] text-muted-foreground">The Atlas collection</p>
        <motion.h1
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          className="mt-2 text-4xl font-semibold tracking-[-0.06em] sm:text-5xl"
        >
          Find something useful.
        </motion.h1>
        <p className="mt-3 max-w-xl leading-7 text-muted-foreground">
          Browse everyday favorites, thoughtful upgrades, and a few things you did not know you needed.
        </p>
      </section>

      {/* Search + filters */}
      <div className="space-y-4">
        <div className="relative max-w-lg">
          <Input
            type="search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Search the shop..."
            aria-label="Search products"
          />
        </div>

        <div className="flex flex-wrap gap-2">
          {CATEGORIES.map((c) => {
            const active = category === c.value;
            return (
              <button
                key={c.label}
                type="button"
                onClick={() => {
                  setCategory(c.value);
                  setPage(1);
                }}
                className={cn(
                  "rounded-full border border-border px-4 py-2 text-sm transition-colors",
                  active
                    ? "bg-primary text-primary-foreground"
                    : "bg-background text-muted-foreground hover:border-foreground/25 hover:bg-muted",
                )}
                aria-pressed={active}
              >
                {c.label}
              </button>
            );
          })}
        </div>
      </div>

      {/* Loading state */}
      {isLoading && (
        <div className="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
          {Array.from({ length: 8 }).map((_, i) => (
            <Card key={i} className="flex flex-col gap-3">
              <Skeleton className="aspect-square w-full rounded-md" />
              <Skeleton className="h-4 w-3/4 rounded-md" />
              <Skeleton className="h-4 w-1/3 rounded-md" />
            </Card>
          ))}
        </div>
      )}

      {/* Error state */}
      {isError && (
        <Card className="flex flex-col items-start gap-3 border-destructive">
          <p className="text-destructive">
            Couldn’t load products: {(error as Error).message}
          </p>
          <Button variant="secondary" onClick={() => refetch()}>
            Retry
          </Button>
        </Card>
      )}

      {/* Empty state */}
      {!isLoading && !isError && data && data.items.length === 0 && (
        <EmptyState
          title="No products found"
          hint={
            query
              ? `Nothing matches “${query}”. Try a different search or clear filters.`
              : "No products in this category yet. Check back soon."
          }
        />
      )}

      {/* Data */}
      {!isError && data && data.items.length > 0 && (
        <>
          <div
            className={cn(
              "grid grid-cols-1 gap-x-5 gap-y-9 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 transition-opacity",
              isFetching && "opacity-60",
            )}
          >
            {data.items.map((p) => (
              <ProductCard key={p.id} product={p} />
            ))}
          </div>

          {/* Pagination */}
          {meta && totalPages > 1 && (
            <div className="flex items-center justify-between pt-2">
              <p className="text-sm text-muted-foreground">
                Page {meta.page} of {totalPages} · {meta.total} results
              </p>
              <div className="flex gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={page <= 1 || isFetching}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                >
                  Previous
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={page >= totalPages || isFetching}
                  onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                >
                  Next
                </Button>
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}

function HeartIcon({ filled }: { filled: boolean }) {
  return (
    <svg viewBox="0 0 24 24" className="h-[18px] w-[18px]" fill={filled ? "currentColor" : "none"} stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
      <path d="M20.8 8.5c0 5-8.8 10-8.8 10s-8.8-5-8.8-10a4.5 4.5 0 0 1 8.1-2.7L12 6.7l.7-.9a4.5 4.5 0 0 1 8.1 2.7Z" />
    </svg>
  );
}
