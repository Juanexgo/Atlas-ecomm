import { motion } from "framer-motion";
import { Link, useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { Badge, Card, Button, EmptyState, Skeleton, ThemeToggle } from "@atlas/ui";
import { formatMoney } from "@atlas/utils";
import { useAuth } from "../store/auth";
import { signOutSupabase } from "../lib/supabase";
import { api, ApiError } from "../lib/api";

export function AccountPage() {
  const navigate = useNavigate();
  const isAuthenticated = useAuth((s) => s.isAuthenticated());
  const email = useAuth((s) => s.email);
  const logout = useAuth((s) => s.logout);
  const source = useAuth((s) => s.source);

  const orders = useQuery({
    queryKey: ["account-orders"],
    queryFn: () => api.orders(),
    enabled: isAuthenticated,
  });

  const authError = orders.error instanceof ApiError && orders.error.status === 401;

  useEffect(() => {
    if (!authError) return;
    void (async () => {
      if (source === "supabase") await signOutSupabase();
      logout();
      navigate({ to: "/login" });
    })();
  }, [authError, logout, navigate, source]);

  async function handleLogout() {
    if (source === "supabase") await signOutSupabase();
    logout();
    navigate({ to: "/" });
  }

  if (!isAuthenticated) {
    return (
      <div className="flex min-h-[70vh] flex-col items-center justify-center px-4">
        <div className="absolute right-4 top-4">
          <ThemeToggle />
        </div>

        <motion.div
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.3, ease: "easeOut" }}
          className="w-full max-w-sm"
        >
          <Card className="flex flex-col gap-6 text-center">
            <div className="space-y-1.5">
              <h1 className="text-2xl font-semibold tracking-tight text-foreground">
                Your account
              </h1>
              <p className="text-sm text-muted-foreground">
                Sign in to view your dashboard, track orders, and manage your wishlist.
              </p>
            </div>
            <Link to="/login">
              <Button size="lg" className="w-full">
                Sign in
              </Button>
            </Link>
            <p className="text-sm text-muted-foreground">
              New to Atlas?{" "}
              <Link
                to="/register"
                className="font-medium text-foreground underline underline-offset-4"
              >
                Create an account
              </Link>
            </p>
          </Card>
        </motion.div>
      </div>
    );
  }

  return (
    <div className="mx-auto w-full max-w-3xl px-4 py-10">
      <div className="absolute right-4 top-4">
        <ThemeToggle />
      </div>

      <motion.div
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.3, ease: "easeOut" }}
        className="flex flex-col gap-8"
      >
        <header className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <div className="space-y-1">
            <h1 className="text-3xl font-semibold tracking-tight text-foreground">
              {email ? `Welcome back, ${email}` : "Welcome back"}
            </h1>
            <p className="text-sm text-muted-foreground">
              Manage your orders, wishlist, and account from one place.
            </p>
          </div>
          <Button variant="ghost" onClick={handleLogout}>
            Log out
          </Button>
        </header>

        <section className="grid gap-4 sm:grid-cols-2">
          <a href="#order-history" className="group block">
            <Card className="flex h-full flex-col gap-2 transition-colors group-hover:bg-muted">
              <h2 className="text-lg font-medium text-foreground">Orders &amp; tracking</h2>
              <p className="text-sm text-muted-foreground">
                Jump to a purchase and follow its fulfillment timeline.
              </p>
            </Card>
          </a>

          <Link to="/wishlist" className="group block">
            <Card className="flex h-full flex-col gap-2 transition-colors group-hover:bg-muted">
              <h2 className="text-lg font-medium text-foreground">Wishlist</h2>
              <p className="text-sm text-muted-foreground">
                Keep track of the pieces you love and move them to your cart anytime.
              </p>
            </Card>
          </Link>
        </section>

        <section id="order-history">
          <Card className="flex flex-col gap-4">
            <div className="space-y-1">
              <h2 className="text-lg font-medium text-foreground">Order history</h2>
              <p className="text-sm text-muted-foreground">
                Your latest purchases and their fulfillment status.
              </p>
            </div>
            {orders.isLoading ? (
              <div className="space-y-3">
                {[0, 1, 2].map((item) => <Skeleton key={item} className="h-16 w-full" />)}
              </div>
            ) : orders.isError ? (
              <EmptyState
                title={authError ? "Session expired" : "No orders yet"}
                hint={
                  authError
                    ? "Sign in again to view your latest purchases."
                    : "Your purchases will appear here after checkout."
                }
              />
            ) : (orders.data?.items.length ?? 0) === 0 ? (
              <EmptyState title="No orders yet" hint="Your purchases will appear here after checkout." />
            ) : (
              <div className="divide-y divide-border">
                {orders.data?.items.map((order) => (
                  <Link
                    key={order.id}
                    to={`/orders/${order.id}`}
                    className="flex flex-wrap items-center justify-between gap-3 py-4 first:pt-0 last:pb-0"
                  >
                    <div>
                      <p className="font-medium text-foreground">{order.number}</p>
                      <p className="text-xs text-muted-foreground">{formatDate(order.placed_at)}</p>
                    </div>
                    <div className="flex items-center gap-3">
                      <Badge tone={order.status === "delivered" ? "success" : order.status === "cancelled" ? "danger" : "info"}>
                        {order.status}
                      </Badge>
                      <span className="font-medium tabular-nums">{formatMoney(order.total)}</span>
                    </div>
                  </Link>
                ))}
              </div>
            )}
          </Card>
        </section>
      </motion.div>
    </div>
  );
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}
