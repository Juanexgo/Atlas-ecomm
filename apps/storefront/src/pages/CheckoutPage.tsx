import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Link, useNavigate } from "@tanstack/react-router";
import { Card, Button, Input, Badge, EmptyState } from "@atlas/ui";
import { formatMoney } from "@atlas/utils";
import { api, ApiError, type CheckoutSession } from "../lib/api";
import { useAuth } from "../store/auth";
import { useCart } from "../store/cart";

export function CheckoutPage() {
  const navigate = useNavigate();
  const authed = useAuth.getState().isAuthenticated();

  const lines = useCart((s) => s.lines);
  const subtotal = useCart((s) => s.subtotal);
  const clear = useCart((s) => s.clear);
  const remove = useCart((s) => s.remove);
  const setQty = useCart((s) => s.setQty);

  const [coupon, setCoupon] = useState("");

  const beginPayment = useMutation({
    mutationFn: async () => {
      const latest = await api.products({ page: 1 });
      const currentSkus = new Map<string, { available: number }>();
      for (const product of latest.items) {
        for (const variant of product.variants) {
          for (const sku of variant.skus) {
            currentSkus.set(sku.id, { available: sku.available });
          }
        }
      }

      let refreshedCart = false;
      for (const line of lines) {
        const current = currentSkus.get(line.skuId);
        if (!current || current.available <= 0) {
          remove(line.skuId);
          refreshedCart = true;
          continue;
        }
        if (line.qty > current.available) {
          setQty(line.skuId, current.available);
          refreshedCart = true;
        }
      }
      if (refreshedCart) {
        throw new Error("We refreshed your cart because availability changed. Review it and try again.");
      }

      const session: CheckoutSession = await api.startCheckout(
        lines.map((l) => ({ sku_id: l.skuId, qty: l.qty })),
        coupon.trim() || undefined,
      );
      const payment = await api.beginPayment(session.id);
      return { session, payment };
    },
    onSuccess: ({ payment }) => {
      if (payment.provider === "stripe" && payment.url) {
        window.location.assign(payment.url);
        return;
      }
      clear();
      if (payment.order_id) {
        navigate({ to: `/orders/${payment.order_id}` });
      }
    },
  });

  const currency = lines[0]?.currency ?? "USD";
  const cartSubtotal = subtotal();
  const session = beginPayment.data?.session;
  const checkoutTotal = session ? session.total.amount : cartSubtotal;
  const checkoutCurrency = session ? session.total.currency : currency;
  const showInstallments = checkoutCurrency === "MXN" && checkoutTotal > 0;

  const errorMessage = (() => {
    const err = beginPayment.error;
    if (!err) return null;
    if (err instanceof ApiError) {
      if (err.code === "insufficient_stock") {
        return "Some items are no longer in stock. Adjust your cart and try again.";
      }
      if (err.code === "sku_unavailable") {
        return "One item changed in the catalog. We refreshed your cart; review it and try again.";
      }
      return err.message || "We couldn’t complete your checkout. Please try again.";
    }
    return (err as Error).message || "Something went wrong. Please try again.";
  })();

  if (!authed) {
    return (
      <div className="mx-auto max-w-md py-16">
        <Card className="flex flex-col items-start gap-4 text-center">
          <div className="space-y-2 text-left">
            <h1 className="text-2xl font-semibold tracking-tight">Sign in to check out</h1>
            <p className="text-muted-foreground">
              You need to be signed in to complete your purchase.
            </p>
          </div>
          <Link to="/login">
            <Button>Go to sign in</Button>
          </Link>
        </Card>
      </div>
    );
  }

  return (
    <motion.div
      initial={{ opacity: 0, y: 12 }}
      animate={{ opacity: 1, y: 0 }}
      className="mx-auto max-w-2xl space-y-8 py-6"
    >
      <header className="space-y-2">
        <h1 className="text-3xl font-semibold tracking-tight">Checkout</h1>
        <p className="text-muted-foreground">Review your order and place it securely.</p>
      </header>

      {lines.length === 0 ? (
        <EmptyState title="Your cart is empty" hint="Add a product before checking out." />
      ) : (
        <div className="space-y-6">
          <Card className="space-y-4">
            <h2 className="text-sm font-medium text-muted-foreground">Items</h2>
            <ul className="divide-y divide-border">
              {lines.map((l) => (
                <li key={l.skuId} className="flex items-center justify-between gap-4 py-3">
                  <div className="min-w-0">
                    <p className="truncate font-medium">{l.title}</p>
                    <p className="text-sm text-muted-foreground">Qty {l.qty}</p>
                  </div>
                  <span className="shrink-0 tabular-nums">
                    {formatMoney({ amount: l.priceAmount * l.qty, currency: l.currency })}
                  </span>
                </li>
              ))}
            </ul>
          </Card>

          <Card className="space-y-3">
            <label htmlFor="coupon" className="text-sm font-medium">
              Coupon code
            </label>
            <div className="flex items-center gap-3">
              <Input
                id="coupon"
                placeholder="Enter code"
                value={coupon}
                onChange={(e) => setCoupon(e.target.value)}
                disabled={beginPayment.isPending}
                className="flex-1"
              />
            </div>
          </Card>

          <Card className="space-y-3">
            <h2 className="text-sm font-medium text-muted-foreground">Order summary</h2>
            <div className="space-y-2 text-sm">
              <div className="flex items-center justify-between">
                <span className="text-muted-foreground">Subtotal</span>
                <span className="tabular-nums">
                  {formatMoney({
                    amount: session ? session.subtotal.amount : cartSubtotal,
                    currency: session ? session.subtotal.currency : currency,
                  })}
                </span>
              </div>
              {session && session.discount.amount > 0 && (
                <div className="flex items-center justify-between">
                  <span className="flex items-center gap-2 text-muted-foreground">
                    Discount
                    <Badge tone="success">Applied</Badge>
                  </span>
                  <span className="tabular-nums text-success">
                    −{formatMoney(session.discount)}
                  </span>
                </div>
              )}
              <div className="flex items-center justify-between border-t border-border pt-2 text-base font-semibold">
                <span>Total</span>
                <span className="tabular-nums">
                  {formatMoney({ amount: checkoutTotal, currency: checkoutCurrency })}
                </span>
              </div>
            </div>
          </Card>

          {showInstallments && (
            <Card className="border-primary/30 bg-primary/5">
              <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:justify-between">
                <div>
                  <p className="text-sm font-semibold text-primary">Hasta 12 meses sin intereses</p>
                  <p className="text-sm text-muted-foreground">
                    Stripe mostrará los plazos disponibles con tarjetas mexicanas elegibles.
                  </p>
                </div>
                <Badge tone="success">
                  12 × {formatMoney({ amount: Math.ceil(checkoutTotal / 12), currency: checkoutCurrency })}
                </Badge>
              </div>
            </Card>
          )}

          {errorMessage && (
            <Card className="flex flex-col items-start gap-3 border-destructive/40">
              <p className="text-destructive">{errorMessage}</p>
              <Button
                variant="secondary"
                onClick={() => beginPayment.mutate()}
                loading={beginPayment.isPending}
              >
                Retry
              </Button>
            </Card>
          )}

          <Button
            size="lg"
            className="w-full"
            loading={beginPayment.isPending}
            disabled={beginPayment.isPending}
            onClick={() => beginPayment.mutate()}
          >
            Continue to secure payment
          </Button>
        </div>
      )}
    </motion.div>
  );
}
