import { useState, type FormEvent } from "react";
import { motion } from "framer-motion";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Button,
  Card,
  Input,
  Badge,
  Skeleton,
  EmptyState,
} from "@atlas/ui";
import { formatMoney, cn } from "@atlas/utils";
import { api, ApiError, type Coupon } from "../lib/api";

type CouponKind = "percentage" | "fixed";

interface FormState {
  code: string;
  kind: CouponKind;
  value: string;
  currency: string;
  min_subtotal: string;
}

const EMPTY_FORM: FormState = {
  code: "",
  kind: "percentage",
  value: "",
  currency: "USD",
  min_subtotal: "",
};

function formatValue(coupon: Coupon): string {
  if (coupon.kind === "percentage") return `${coupon.value}%`;
  return formatMoney({ amount: coupon.value, currency: "USD" });
}

function formatDate(iso: string | null): string {
  if (!iso) return "Never";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

export function CouponsPage() {
  const queryClient = useQueryClient();
  const [form, setForm] = useState<FormState>(EMPTY_FORM);
  const [formError, setFormError] = useState<string | null>(null);
  const [createError, setCreateError] = useState<string | null>(null);

  const couponsQuery = useQuery({
    queryKey: ["coupons"],
    queryFn: () => api.coupons(),
  });

  const createMutation = useMutation({
    mutationFn: (body: {
      code: string;
      kind: string;
      value: number;
      currency?: string;
      min_subtotal?: number;
    }) => api.createCoupon(body),
    onSuccess: () => {
      setForm(EMPTY_FORM);
      setFormError(null);
      setCreateError(null);
      queryClient.invalidateQueries({ queryKey: ["coupons"] });
    },
    onError: (err) => {
      setCreateError(
        err instanceof ApiError ? err.message : "Failed to create coupon.",
      );
    },
  });

  const deactivateMutation = useMutation({
    mutationFn: (id: string) => api.deactivateCoupon(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["coupons"] });
    },
  });

  function patch<K extends keyof FormState>(key: K, val: FormState[K]) {
    setForm((prev) => ({ ...prev, [key]: val }));
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setCreateError(null);

    const code = form.code.trim().toUpperCase();
    if (!code) {
      setFormError("Coupon code is required.");
      return;
    }
    if (!/^[A-Z0-9_-]+$/.test(code)) {
      setFormError("Code may only contain letters, numbers, dashes and underscores.");
      return;
    }

    const value = Number(form.value);
    if (!form.value.trim() || Number.isNaN(value) || value <= 0) {
      setFormError("Value must be a number greater than zero.");
      return;
    }
    if (form.kind === "percentage" && value > 100) {
      setFormError("Percentage value cannot exceed 100.");
      return;
    }

    let min_subtotal: number | undefined;
    if (form.min_subtotal.trim()) {
      const ms = Number(form.min_subtotal);
      if (Number.isNaN(ms) || ms < 0) {
        setFormError("Minimum subtotal must be a non-negative number.");
        return;
      }
      min_subtotal = Math.round(ms);
    }

    setFormError(null);

    createMutation.mutate({
      code,
      kind: form.kind,
      // Fixed amounts are in minor units; percentage is a whole-number percent.
      value: form.kind === "fixed" ? Math.round(value) : Math.round(value),
      currency: form.kind === "fixed" ? form.currency.trim().toUpperCase() : undefined,
      min_subtotal,
    });
  }

  const coupons = couponsQuery.data ?? [];

  return (
    <div className="mx-auto max-w-6xl text-foreground">
        <header className="mb-8 flex items-start justify-between gap-4">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight">Promotions</h1>
            <p className="mt-1 text-sm text-muted-foreground">
              Manage discount coupons and promotional codes.
            </p>
          </div>
        </header>

        <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
          {/* Create form */}
          <Card className="lg:col-span-1">
            <h2 className="text-base font-semibold">Create coupon</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              Add a new discount code to your store.
            </p>

            <form onSubmit={handleSubmit} className="mt-5 space-y-4">
              <div className="space-y-1.5">
                <label htmlFor="code" className="text-sm font-medium">
                  Code
                </label>
                <Input
                  id="code"
                  value={form.code}
                  onChange={(e) => patch("code", e.target.value.toUpperCase())}
                  placeholder="SUMMER25"
                  autoComplete="off"
                  className="uppercase"
                />
              </div>

              <div className="space-y-1.5">
                <label htmlFor="kind" className="text-sm font-medium">
                  Type
                </label>
                <select
                  id="kind"
                  value={form.kind}
                  onChange={(e) => patch("kind", e.target.value as CouponKind)}
                  className="flex h-10 w-full rounded-md border border-border bg-background px-3 text-sm outline-none focus:border-primary"
                >
                  <option value="percentage">Percentage off</option>
                  <option value="fixed">Fixed amount off</option>
                </select>
              </div>

              <div className="space-y-1.5">
                <label htmlFor="value" className="text-sm font-medium">
                  {form.kind === "percentage" ? "Percent (1-100)" : "Amount (minor units)"}
                </label>
                <Input
                  id="value"
                  type="number"
                  min={1}
                  step={1}
                  value={form.value}
                  onChange={(e) => patch("value", e.target.value)}
                  placeholder={form.kind === "percentage" ? "25" : "1000"}
                />
              </div>

              {form.kind === "fixed" && (
                <div className="space-y-1.5">
                  <label htmlFor="currency" className="text-sm font-medium">
                    Currency
                  </label>
                  <Input
                    id="currency"
                    value={form.currency}
                    onChange={(e) => patch("currency", e.target.value.toUpperCase())}
                    placeholder="USD"
                    maxLength={3}
                    className="uppercase"
                  />
                </div>
              )}

              <div className="space-y-1.5">
                <label htmlFor="min_subtotal" className="text-sm font-medium">
                  Min subtotal{" "}
                  <span className="text-muted-foreground">(optional, minor units)</span>
                </label>
                <Input
                  id="min_subtotal"
                  type="number"
                  min={0}
                  step={1}
                  value={form.min_subtotal}
                  onChange={(e) => patch("min_subtotal", e.target.value)}
                  placeholder="5000"
                />
              </div>

              {formError && (
                <p className="text-sm text-destructive" role="alert">
                  {formError}
                </p>
              )}
              {createError && (
                <p className="text-sm text-destructive" role="alert">
                  {createError}
                </p>
              )}

              <Button
                type="submit"
                variant="primary"
                size="md"
                loading={createMutation.isPending}
                className="w-full"
              >
                Create coupon
              </Button>
            </form>
          </Card>

          {/* Coupons table */}
          <Card className="lg:col-span-2">
            <div className="mb-4 flex items-center justify-between">
              <h2 className="text-base font-semibold">Coupons</h2>
              {!couponsQuery.isLoading && !couponsQuery.isError && (
                <Badge tone="info">{coupons.length} total</Badge>
              )}
            </div>

            {couponsQuery.isLoading && (
              <div className="space-y-3">
                {Array.from({ length: 5 }).map((_, i) => (
                  <Skeleton key={i} className="h-12 w-full rounded-md" />
                ))}
              </div>
            )}

            {couponsQuery.isError && (
              <div className="flex flex-col items-center gap-3 py-10 text-center">
                <p className="text-sm text-destructive">
                  {couponsQuery.error instanceof ApiError
                    ? couponsQuery.error.message
                    : "Could not load coupons."}
                </p>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => couponsQuery.refetch()}
                  loading={couponsQuery.isFetching}
                >
                  Retry
                </Button>
              </div>
            )}

            {!couponsQuery.isLoading && !couponsQuery.isError && coupons.length === 0 && (
              <EmptyState
                title="No coupons yet"
                hint="Create your first promotional code using the form."
              />
            )}

            {!couponsQuery.isLoading && !couponsQuery.isError && coupons.length > 0 && (
              <div className="overflow-x-auto">
                <table className="w-full border-collapse text-sm">
                  <thead>
                    <tr className="border-b border-border text-left text-xs uppercase tracking-wide text-muted-foreground">
                      <th className="px-3 py-2 font-medium">Code</th>
                      <th className="px-3 py-2 font-medium">Kind</th>
                      <th className="px-3 py-2 font-medium">Value</th>
                      <th className="px-3 py-2 font-medium">Min subtotal</th>
                      <th className="px-3 py-2 font-medium">Status</th>
                      <th className="px-3 py-2 font-medium">Expires</th>
                      <th className="px-3 py-2 text-right font-medium">Actions</th>
                    </tr>
                  </thead>
                  <tbody>
                    {coupons.map((c) => (
                      <motion.tr
                        key={c.id}
                        initial={{ opacity: 0 }}
                        animate={{ opacity: 1 }}
                        className={cn(
                          "border-b border-border align-middle",
                          !c.active && "text-muted-foreground",
                        )}
                      >
                        <td className="px-3 py-3 font-mono font-medium">{c.code}</td>
                        <td className="px-3 py-3 capitalize">{c.kind}</td>
                        <td className="px-3 py-3">{formatValue(c)}</td>
                        <td className="px-3 py-3">
                          {c.min_subtotal > 0
                            ? formatMoney({ amount: c.min_subtotal, currency: "USD" })
                            : "—"}
                        </td>
                        <td className="px-3 py-3">
                          {c.active ? (
                            <Badge tone="success">Active</Badge>
                          ) : (
                            <Badge tone="neutral">Inactive</Badge>
                          )}
                        </td>
                        <td className="px-3 py-3">{formatDate(c.expires_at)}</td>
                        <td className="px-3 py-3 text-right">
                          {c.active && (
                            <Button
                              variant="destructive"
                              size="sm"
                              loading={
                                deactivateMutation.isPending &&
                                deactivateMutation.variables === c.id
                              }
                              onClick={() => deactivateMutation.mutate(c.id)}
                            >
                              Deactivate
                            </Button>
                          )}
                        </td>
                      </motion.tr>
                    ))}
                  </tbody>
                </table>

                {deactivateMutation.isError && (
                  <p className="mt-3 text-sm text-destructive" role="alert">
                    {deactivateMutation.error instanceof ApiError
                      ? deactivateMutation.error.message
                      : "Failed to deactivate coupon."}
                  </p>
                )}
              </div>
            )}
          </Card>
        </div>
    </div>
  );
}
