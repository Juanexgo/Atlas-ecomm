import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Link, useParams } from "@tanstack/react-router";
import { Button, Card, Badge, Skeleton, EmptyState } from "@atlas/ui";
import { formatMoney, cn } from "@atlas/utils";
import type { Product, Variant, Sku } from "@atlas/types";
import { api } from "../lib/api";
import { useCart } from "../store/cart";
import { useWishlist } from "../store/wishlist";
import { ProductImage } from "../components/ProductImage";

export function ProductDetailPage() {
  const { slug } = useParams({ strict: false });

  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ["product", slug],
    queryFn: () => api.product(slug as string),
    enabled: Boolean(slug),
  });

  if (isLoading) return <ProductDetailSkeleton />;

  if (isError) {
    return (
      <Card className="mx-auto flex max-w-md flex-col items-center gap-4 text-center">
        <p className="text-destructive">
          Couldn’t load this product: {(error as Error).message}
        </p>
        <Button variant="secondary" onClick={() => refetch()}>
          Retry
        </Button>
        <Link to="/products" className="text-sm text-muted-foreground hover:text-foreground">
          ← Back to catalog
        </Link>
      </Card>
    );
  }

  if (!data) {
    return (
      <div className="mx-auto max-w-md">
        <EmptyState title="Product not found" hint="It may have been removed or is no longer available." />
        <div className="mt-4 text-center">
          <Link to="/products" className="text-sm text-muted-foreground hover:text-foreground">
            ← Back to catalog
          </Link>
        </div>
      </div>
    );
  }

  return <ProductDetail product={data} />;
}

function ProductDetail({ product }: { product: Product }) {
  const add = useCart((s) => s.add);
  const toggleSaved = useWishlist((s) => s.toggle);
  const saved = useWishlist((s) => s.has(product.slug));

  const variants = product.variants ?? [];
  const [variantId, setVariantId] = useState<string | undefined>(variants[0]?.id);
  const activeVariant: Variant | undefined =
    variants.find((v) => v.id === variantId) ?? variants[0];

  const skus = activeVariant?.skus ?? [];
  const [skuId, setSkuId] = useState<string | undefined>(skus[0]?.id);
  const activeSku: Sku | undefined =
    skus.find((s) => s.id === skuId) ?? skus[0];

  const [qty, setQty] = useState(1);
  const [added, setAdded] = useState(false);

  const images = product.images ?? [];
  const [activeImage, setActiveImage] = useState(0);

  const available = activeSku?.available ?? 0;
  const soldOut = available <= 0;
  const cappedQty = Math.min(qty, Math.max(available, 1));

  function selectVariant(v: Variant) {
    setVariantId(v.id);
    const firstSku = v.skus?.[0];
    setSkuId(firstSku?.id);
    setQty(1);
    setAdded(false);
  }

  function handleAdd() {
    if (!activeSku || soldOut) return;
    add({
      skuId: activeSku.id,
      title:
        activeVariant && activeVariant.title
          ? `${product.title} — ${activeVariant.title}`
          : product.title,
        priceAmount: activeSku.price.amount,
        currency: activeSku.price.currency,
        qty: cappedQty,
        image: product.images[0],
        slug: product.slug,
      });
    setAdded(true);
  }

  const rating = product.rating;
  const onSale = activeSku?.compare_at && activeSku.compare_at.amount > activeSku.price.amount;
  const showInstallments = activeSku?.price.currency === "MXN";
  const monthlyInstallment = activeSku
    ? { amount: Math.ceil(activeSku.price.amount / 12), currency: activeSku.price.currency }
    : null;

  return (
    <div className="space-y-16">
      <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-[0.15em] text-muted-foreground">
        <Link to="/" className="hover:text-foreground">Home</Link>
        <span>/</span>
        <Link to="/products" className="hover:text-foreground">Shop</Link>
        <span>/</span>
        <span className="line-clamp-1 text-foreground">{product.title}</span>
      </div>

      <div className="grid grid-cols-1 gap-12 lg:grid-cols-2">
        {/* Gallery */}
        <div className="space-y-4">
          <motion.div
            key={activeImage}
            initial={{ opacity: 0.4 }}
            animate={{ opacity: 1 }}
            transition={{ duration: 0.25 }}
            className="aspect-square overflow-hidden rounded-3xl border border-border bg-muted"
          >
            <ProductImage
              src={images[activeImage]}
              alt={product.title}
              className="h-full w-full object-cover"
            />
          </motion.div>

          {images.length > 1 && (
            <div className="grid grid-cols-5 gap-3">
              {images.map((img, i) => (
                <button
                  key={img + i}
                  type="button"
                  onClick={() => setActiveImage(i)}
                  className={cn(
                    "aspect-square overflow-hidden rounded-md border bg-muted transition",
                    i === activeImage ? "border-primary" : "border-border opacity-70 hover:opacity-100"
                  )}
                >
                  <ProductImage src={img} alt={`${product.title} ${i + 1}`} className="h-full w-full object-cover" />
                </button>
              ))}
            </div>
          )}
        </div>

        {/* Details */}
        <div className="space-y-6">
          <div className="space-y-2">
            {product.brand && (
              <p className="text-sm uppercase tracking-wide text-muted-foreground">{product.brand}</p>
            )}
            <h1 className="text-4xl font-semibold tracking-[-0.06em]">{product.title}</h1>
            <div className="flex items-center gap-3">
              {typeof rating === "number" && (
                <span className="flex items-center gap-1 text-sm text-warning">
                  <Stars rating={rating} />
                  <span className="text-muted-foreground">{rating.toFixed(1)}</span>
                </span>
              )}
              {product.category && <Badge tone="neutral">{product.category}</Badge>}
              {onSale && <Badge tone="success">Sale</Badge>}
            </div>
          </div>

          <div className="flex items-baseline gap-3">
            {activeSku ? (
              <>
                <span className="text-2xl font-semibold">{formatMoney(activeSku.price)}</span>
                {activeSku.compare_at && activeSku.compare_at.amount > activeSku.price.amount && (
                  <span className="text-lg text-muted-foreground line-through">
                    {formatMoney(activeSku.compare_at)}
                  </span>
                )}
              </>
            ) : (
              <span className="text-muted-foreground">Price unavailable</span>
            )}
          </div>

          {showInstallments && monthlyInstallment && (
            <Card className="border-primary/30 bg-primary/5 p-4">
              <p className="text-sm font-semibold text-primary">Hasta 12 meses sin intereses</p>
              <p className="mt-1 text-sm text-muted-foreground">
                Desde {formatMoney(monthlyInstallment)} al mes con tarjetas mexicanas elegibles. Stripe mostrará los planes disponibles al pagar.
              </p>
            </Card>
          )}

          {product.description && (
            <p className="leading-relaxed text-muted-foreground">{product.description}</p>
          )}

          {/* Variant selector */}
          {variants.length > 1 && (
            <div className="space-y-2">
              <p className="text-sm font-medium">Variant</p>
              <div className="flex flex-wrap gap-2">
                {variants.map((v) => (
                  <Button
                    key={v.id}
                    size="sm"
                    variant={v.id === activeVariant?.id ? "primary" : "secondary"}
                    onClick={() => selectVariant(v)}
                  >
                    {v.title}
                  </Button>
                ))}
              </div>
            </div>
          )}

          {/* SKU selector */}
          {skus.length > 1 && (
            <div className="space-y-2">
              <p className="text-sm font-medium">Option</p>
              <div className="flex flex-wrap gap-2">
                {skus.map((s) => (
                  <Button
                    key={s.id}
                    size="sm"
                    variant={s.id === activeSku?.id ? "primary" : "secondary"}
                    disabled={s.available <= 0}
                    onClick={() => {
                      setSkuId(s.id);
                      setQty(1);
                      setAdded(false);
                    }}
                  >
                    {s.code}
                  </Button>
                ))}
              </div>
            </div>
          )}

          {/* Availability */}
          <div>
            {soldOut ? (
              <Badge tone="danger">Sold out</Badge>
            ) : available <= 5 ? (
              <Badge tone="warning">Only {available} left</Badge>
            ) : (
              <Badge tone="success">In stock</Badge>
            )}
          </div>

          {/* Quantity stepper */}
          <div className="space-y-2">
            <p className="text-sm font-medium">Quantity</p>
            <div className="flex items-center gap-2">
              <Button
                size="sm"
                variant="secondary"
                disabled={soldOut || cappedQty <= 1}
                onClick={() => {
                  setQty((q) => Math.max(1, q - 1));
                  setAdded(false);
                }}
                aria-label="Decrease quantity"
              >
                −
              </Button>
              <span className="w-10 text-center tabular-nums">{cappedQty}</span>
              <Button
                size="sm"
                variant="secondary"
                disabled={soldOut || cappedQty >= available}
                onClick={() => {
                  setQty((q) => Math.min(available, q + 1));
                  setAdded(false);
                }}
                aria-label="Increase quantity"
              >
                +
              </Button>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <Button size="lg" className="rounded-full px-8" disabled={soldOut || !activeSku} onClick={handleAdd}>
              {soldOut ? "Sold out" : "Add to cart"}
            </Button>
            <Button
              size="lg"
              variant="secondary"
              className="rounded-full px-5"
              onClick={() =>
                toggleSaved({
                  slug: product.slug,
                  title: product.title,
                  image: product.images[0],
                  priceAmount: activeSku?.price.amount,
                  currency: activeSku?.price.currency,
                })
              }
            >
              <HeartIcon filled={saved} />
              {saved ? "Saved" : "Save for later"}
            </Button>
            {added && !soldOut && <span className="text-sm text-success">Added to cart</span>}
          </div>

          <div className="grid gap-3 border-t border-border pt-6 text-sm text-muted-foreground sm:grid-cols-3">
            <p><strong className="block text-foreground">Ships quickly</strong>Ready to leave our warehouse.</p>
            <p><strong className="block text-foreground">Easy returns</strong>30 days to change your mind.</p>
            <p><strong className="block text-foreground">Secure checkout</strong>Your details stay protected.</p>
          </div>
        </div>
      </div>

      <RelatedProducts category={product.category ?? undefined} excludeId={product.id} />

      <ReviewsSection rating={rating ?? undefined} />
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

function RelatedProducts({ category, excludeId }: { category?: string; excludeId: string }) {
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["products", { category, related: true }],
    queryFn: () => api.products({ category }),
    enabled: Boolean(category),
  });

  const items = useMemo(
    () => (data?.items ?? []).filter((p) => p.id !== excludeId).slice(0, 4),
    [data, excludeId]
  );

  if (!category) return null;

  return (
    <section className="space-y-4">
      <h2 className="text-xl font-semibold tracking-tight">You may also like</h2>

      {isLoading && (
        <div className="grid grid-cols-2 gap-5 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Card key={i} className="flex flex-col gap-3">
              <Skeleton className="aspect-square w-full rounded-md" />
              <Skeleton className="h-4 w-3/4" />
              <Skeleton className="h-4 w-1/3" />
            </Card>
          ))}
        </div>
      )}

      {isError && (
        <Card className="flex items-center justify-between gap-3 border-destructive/40">
          <p className="text-destructive">Couldn’t load related products.</p>
          <Button variant="secondary" size="sm" onClick={() => refetch()}>
            Retry
          </Button>
        </Card>
      )}

      {!isLoading && !isError && items.length === 0 && (
        <EmptyState title="Nothing related yet" hint="Explore the rest of the catalog." />
      )}

      {items.length > 0 && (
        <div className="grid grid-cols-2 gap-5 lg:grid-cols-4">
          {items.map((p) => {
            const sku = p.variants[0]?.skus[0];
            return (
              <Link key={p.id} to={`/products/${p.slug}`}>
                <Card className="flex h-full flex-col gap-3 transition hover:border-primary">
                  <div className="aspect-square overflow-hidden rounded-md bg-muted">
                    <ProductImage src={p.images[0]} alt={p.title} className="h-full w-full object-cover" />
                  </div>
                  <div>
                    <h3 className="line-clamp-1 font-medium">{p.title}</h3>
                    {sku && <p className="text-sm text-muted-foreground">{formatMoney(sku.price)}</p>}
                  </div>
                </Card>
              </Link>
            );
          })}
        </div>
      )}
    </section>
  );
}

function ReviewsSection({ rating }: { rating?: number }) {
  return (
    <section className="space-y-4">
      <h2 className="text-xl font-semibold tracking-tight">Reviews</h2>
      <Card className="flex flex-col items-start gap-3">
        {typeof rating === "number" ? (
          <div className="flex items-center gap-3">
            <span className="text-3xl font-semibold tabular-nums">{rating.toFixed(1)}</span>
            <div className="flex flex-col">
              <span className="flex text-warning">
                <Stars rating={rating} />
              </span>
              <span className="text-sm text-muted-foreground">Average customer rating</span>
            </div>
          </div>
        ) : (
          <EmptyState title="No reviews yet" hint="Be the first to share your experience." />
        )}
        <p className="text-sm text-muted-foreground">
          Detailed customer reviews are coming soon.
        </p>
      </Card>
    </section>
  );
}

function Stars({ rating }: { rating: number }) {
  const full = Math.round(rating);
  return (
    <span aria-label={`${rating.toFixed(1)} out of 5`}>
      {Array.from({ length: 5 }).map((_, i) => (
        <span key={i} className={i < full ? "text-warning" : "text-muted-foreground"}>
          ★
        </span>
      ))}
    </span>
  );
}

function ProductDetailSkeleton() {
  return (
    <div className="space-y-16">
      <Skeleton className="h-4 w-32" />
      <div className="grid grid-cols-1 gap-12 lg:grid-cols-2">
        <div className="space-y-4">
          <Skeleton className="aspect-square w-full rounded-lg" />
          <div className="grid grid-cols-5 gap-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <Skeleton key={i} className="aspect-square w-full rounded-md" />
            ))}
          </div>
        </div>
        <div className="space-y-6">
          <Skeleton className="h-4 w-24" />
          <Skeleton className="h-8 w-2/3" />
          <Skeleton className="h-6 w-32" />
          <Skeleton className="h-20 w-full" />
          <Skeleton className="h-10 w-40" />
          <Skeleton className="h-12 w-44" />
        </div>
      </div>
    </div>
  );
}
