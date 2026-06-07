import { Link } from "@tanstack/react-router";
import { motion, AnimatePresence } from "framer-motion";
import { Button, Card, Badge, EmptyState } from "@atlas/ui";
import { formatMoney, cn } from "@atlas/utils";
import { useCart } from "../store/cart";
import { ProductImage } from "../components/ProductImage";

export function CartPage() {
  const lines = useCart((s) => s.lines);
  const setQty = useCart((s) => s.setQty);
  const remove = useCart((s) => s.remove);
  const count = useCart((s) => s.count());
  const subtotal = useCart((s) => s.subtotal());

  const currency = lines[0]?.currency ?? "USD";

  return (
    <div className="mx-auto max-w-5xl py-4">
      <Link to="/products" className="text-sm text-muted-foreground transition-colors hover:text-foreground">
        &larr; Continue shopping
      </Link>

      <main className="py-8">
        <div className="mb-8 flex items-end justify-between">
          <div>
            <h1 className="text-3xl font-semibold tracking-tight">Your cart</h1>
            <p className="mt-1 text-sm text-muted-foreground">
              {count === 0
                ? "Nothing here yet."
                : `${count} ${count === 1 ? "item" : "items"} in your cart`}
            </p>
          </div>
        </div>

        {lines.length === 0 ? (
          <Card className="flex flex-col items-center gap-6 py-16">
            <EmptyState
              title="Your cart is empty"
              hint="Browse the catalog and add a few things you love."
            />
            <Link to="/products">
              <Button variant="primary" size="md">
                Browse products
              </Button>
            </Link>
          </Card>
        ) : (
          <div className="grid grid-cols-1 gap-8 lg:grid-cols-[1fr_20rem]">
            <ul className="flex flex-col gap-4">
              <AnimatePresence initial={false}>
                {lines.map((line) => (
                  <motion.li
                    key={line.skuId}
                    layout
                    initial={{ opacity: 0, y: 8 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, height: 0, marginBottom: 0 }}
                    transition={{ duration: 0.18, ease: "easeOut" }}
                  >
                    <Card className="flex flex-wrap items-center gap-4 rounded-2xl sm:flex-nowrap">
                      {line.slug ? (
                        <Link to="/products/$slug" params={{ slug: line.slug }} className="h-20 w-20 shrink-0 overflow-hidden rounded-xl bg-muted">
                          <ProductImage src={line.image} alt="" className="h-full w-full object-cover" />
                        </Link>
                      ) : (
                        <div className="h-20 w-20 shrink-0 rounded-xl bg-muted" />
                      )}
                      <div className="min-w-0 flex-1">
                        <p className="truncate font-medium">{line.title}</p>
                        <p className="mt-0.5 text-sm text-muted-foreground">
                          {formatMoney({ amount: line.priceAmount, currency: line.currency })} each
                        </p>
                      </div>

                      <QtyStepper
                        qty={line.qty}
                        onChange={(next) => setQty(line.skuId, next)}
                      />

                      <div className="w-24 text-right font-medium tabular-nums">
                        {formatMoney({
                          amount: line.priceAmount * line.qty,
                          currency: line.currency,
                        })}
                      </div>

                      <Button
                        variant="ghost"
                        size="sm"
                        aria-label={`Remove ${line.title}`}
                        onClick={() => remove(line.skuId)}
                      >
                        Remove
                      </Button>
                    </Card>
                  </motion.li>
                ))}
              </AnimatePresence>
            </ul>

            <aside className="lg:sticky lg:top-10 lg:self-start">
              <Card className="flex flex-col gap-5">
                <div className="flex items-center justify-between">
                  <h2 className="text-lg font-semibold">Summary</h2>
                  <Badge tone="info">{count}</Badge>
                </div>

                <div className="flex flex-col gap-2 text-sm">
                  <div className="flex items-center justify-between text-muted-foreground">
                    <span>Subtotal</span>
                    <span className="tabular-nums text-foreground">
                      {formatMoney({ amount: subtotal, currency })}
                    </span>
                  </div>
                  <div className="flex items-center justify-between text-muted-foreground">
                    <span>Shipping</span>
                    <span>Calculated at checkout</span>
                  </div>
                </div>

                <div className="border-t border-border pt-4">
                  <div className="flex items-center justify-between font-medium">
                    <span>Total</span>
                    <span className="tabular-nums">
                      {formatMoney({ amount: subtotal, currency })}
                    </span>
                  </div>
                </div>

                <Link to="/checkout" className="block">
                  <Button
                    variant="primary"
                    size="lg"
                    className={cn("w-full")}
                    disabled={lines.length === 0}
                  >
                    Proceed to checkout
                  </Button>
                </Link>

                <p className="text-center text-xs text-muted-foreground">
                  Taxes and shipping calculated at checkout.
                </p>
              </Card>
            </aside>
          </div>
        )}
      </main>
    </div>
  );
}

function QtyStepper({
  qty,
  onChange,
}: {
  qty: number;
  onChange: (next: number) => void;
}) {
  return (
    <div className="flex items-center gap-1 rounded-md border border-border bg-muted p-1">
      <Button
        variant="ghost"
        size="sm"
        aria-label="Decrease quantity"
        disabled={qty <= 1}
        onClick={() => onChange(Math.max(1, qty - 1))}
      >
        &minus;
      </Button>
      <span className="w-8 text-center text-sm font-medium tabular-nums">{qty}</span>
      <Button
        variant="ghost"
        size="sm"
        aria-label="Increase quantity"
        onClick={() => onChange(qty + 1)}
      >
        +
      </Button>
    </div>
  );
}
