import { Link, useNavigate } from "@tanstack/react-router";
import { motion, AnimatePresence } from "framer-motion";
import { useQueries } from "@tanstack/react-query";
import { Button, Card, Badge, Skeleton, EmptyState } from "@atlas/ui";
import { formatMoney, cn } from "@atlas/utils";
import type { Product, Sku } from "@atlas/types";
import { api } from "../lib/api";
import { useCart } from "../store/cart";
import { useWishlist, type WishlistItem } from "../store/wishlist";
import { ProductImage } from "../components/ProductImage";

// First in-stock sku across all variants, used for pricing + add-to-cart.
function firstSellableSku(product: Product): Sku | undefined {
  for (const variant of product.variants ?? []) {
    const sku = (variant.skus ?? []).find((s) => s.available > 0) ?? variant.skus?.[0];
    if (sku) return sku;
  }
  return undefined;
}

export function WishlistPage() {
  const items = useWishlist((s) => s.items);
  const remove = useWishlist((s) => s.remove);
  const clear = useWishlist((s) => s.clear);
  const addToCart = useCart((s) => s.add);
  const navigate = useNavigate();

  // One query per saved slug so each card resolves/retries independently.
  const queries = useQueries({
    queries: items.map((item) => ({
      queryKey: ["product", item.slug],
      queryFn: () => api.product(item.slug),
      staleTime: 60_000,
    })),
  });

  return (
    <div className="mx-auto max-w-5xl py-4">
      <Link
        to="/products"
        className="text-sm text-muted-foreground transition-colors hover:text-foreground"
      >
        &larr; Continue shopping
      </Link>
      <main className="py-8">
        <div className="mb-8 flex items-end justify-between gap-4">
          <div>
            <h1 className="text-3xl font-semibold tracking-tight">Wishlist</h1>
            <p className="mt-1 text-sm text-muted-foreground">
              {items.length === 0
                ? "Save things you love for later."
                : `${items.length} saved ${items.length === 1 ? "item" : "items"}`}
            </p>
          </div>
          {items.length > 0 && (
            <Button variant="ghost" size="sm" onClick={clear}>
              Clear all
            </Button>
          )}
        </div>

        {items.length === 0 ? (
          <Card className="flex flex-col items-center gap-6 py-16">
            <EmptyState
              title="Your wishlist is empty"
              hint="Tap the save icon on any product to keep it here."
            />
            <Link to="/products">
              <Button variant="primary" size="md">
                Browse products
              </Button>
            </Link>
          </Card>
        ) : (
          <ul className="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
            <AnimatePresence initial={false}>
              {items.map((item, index) => {
                const query = queries[index];
                return (
                  <motion.li
                    key={item.slug}
                    layout
                    initial={{ opacity: 0, y: 10 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, scale: 0.97 }}
                    transition={{ duration: 0.18, ease: "easeOut" }}
                  >
                    <WishlistCard
                      item={item}
                      product={query?.data}
                      isLoading={query?.isLoading ?? true}
                      isError={query?.isError ?? false}
                      onRetry={() => query?.refetch()}
                      onRemove={() => remove(item.slug)}
                      onMoveToCart={(sku) => {
                        addToCart({
                          skuId: sku.id,
                          title: query?.data?.title ?? item.title,
                          priceAmount: sku.price.amount,
                          currency: sku.price.currency,
                          qty: 1,
                          image: query?.data?.images?.[0] ?? item.image,
                          slug: query?.data?.slug ?? item.slug,
                        });
                        remove(item.slug);
                        navigate({ to: "/cart" });
                      }}
                    />
                  </motion.li>
                );
              })}
            </AnimatePresence>
          </ul>
        )}
      </main>
    </div>
  );
}

function WishlistCard({
  item,
  product,
  isLoading,
  isError,
  onRetry,
  onRemove,
  onMoveToCart,
}: {
  item: WishlistItem;
  product?: Product;
  isLoading: boolean;
  isError: boolean;
  onRetry: () => void;
  onRemove: () => void;
  onMoveToCart: (sku: Sku) => void;
}) {
  if (isLoading) {
    return (
      <Card className="flex h-full flex-col gap-4">
        <Skeleton className="aspect-square w-full rounded-md" />
        <Skeleton className="h-4 w-3/4 rounded-md" />
        <Skeleton className="h-4 w-1/3 rounded-md" />
        <div className="mt-auto flex gap-2 pt-2">
          <Skeleton className="h-9 flex-1 rounded-md" />
          <Skeleton className="h-9 w-9 rounded-md" />
        </div>
      </Card>
    );
  }

  if (isError || !product) {
    return (
      <Card className="flex h-full flex-col gap-4">
        <div className="flex flex-1 flex-col items-center justify-center gap-3 py-8 text-center">
          <p className="font-medium">{item.title}</p>
          <p className="text-sm text-destructive">Couldn&apos;t load this product.</p>
          <div className="flex gap-2">
            <Button variant="secondary" size="sm" onClick={onRetry}>
              Retry
            </Button>
            <Button variant="ghost" size="sm" onClick={onRemove}>
              Remove
            </Button>
          </div>
        </div>
      </Card>
    );
  }

  const sku = firstSellableSku(product);
  const image = product.images?.[0] ?? item.image;
  const inStock = (sku?.available ?? 0) > 0;

  return (
    <Card className="flex h-full flex-col gap-4">
      <Link to={`/products/${product.slug}`} className="group block">
        <div className="aspect-square w-full overflow-hidden rounded-md border border-border bg-muted">
          <ProductImage
            src={image}
            alt={product.title}
            className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
            loading="lazy"
          />
        </div>
      </Link>

      <div className="flex flex-1 flex-col gap-1">
        {product.brand && (
          <span className="text-xs uppercase tracking-wide text-muted-foreground">
            {product.brand}
          </span>
        )}
        <Link
          to={`/products/${product.slug}`}
          className="line-clamp-2 font-medium leading-snug transition-colors hover:text-primary"
        >
          {product.title}
        </Link>
        <div className="mt-1 flex items-center gap-2">
          {sku ? (
            <span className="font-medium tabular-nums">
              {formatMoney({ amount: sku.price.amount, currency: sku.price.currency })}
            </span>
          ) : (
            <span className="text-sm text-muted-foreground">Unavailable</span>
          )}
          <Badge tone={inStock ? "success" : "neutral"}>
            {inStock ? "In stock" : "Sold out"}
          </Badge>
        </div>
      </div>

      <div className="mt-auto flex gap-2 pt-1">
        <Button
          variant="primary"
          size="sm"
          className={cn("flex-1")}
          disabled={!sku || !inStock}
          onClick={() => sku && onMoveToCart(sku)}
        >
          Move to cart
        </Button>
        <Button
          variant="ghost"
          size="sm"
          aria-label={`Remove ${product.title} from wishlist`}
          onClick={onRemove}
        >
          Remove
        </Button>
      </div>
    </Card>
  );
}
