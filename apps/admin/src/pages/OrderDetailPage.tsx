import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Link, useParams } from "@tanstack/react-router";
import { Button, Card, Badge, Skeleton, EmptyState } from "@atlas/ui";
import { formatMoney, cn } from "@atlas/utils";
import type { Order, OrderStatus } from "@atlas/types";
import { api, ApiError } from "../lib/api";

// FSM: which forward transition (if any) each status allows, plus cancellability.
const NEXT: Partial<Record<OrderStatus, OrderStatus>> = {
  created: "processing",
  processing: "packed",
  packed: "shipped",
  shipped: "delivered",
};
const CANCELLABLE: OrderStatus[] = ["created", "processing", "packed"];

const ACTION_LABEL: Record<OrderStatus, string> = {
  created: "Mark created",
  processing: "Start processing",
  packed: "Mark packed",
  shipped: "Mark shipped",
  delivered: "Mark delivered",
  returned: "Mark returned",
  cancelled: "Cancel order",
};

function statusTone(s: OrderStatus): "neutral" | "success" | "warning" | "danger" | "info" {
  switch (s) {
    case "delivered":
      return "success";
    case "shipped":
    case "packed":
      return "info";
    case "processing":
    case "created":
      return "warning";
    case "returned":
      return "neutral";
    case "cancelled":
      return "danger";
    default:
      return "neutral";
  }
}

function DetailSkeleton() {
  return (
    <div className="space-y-6">
      <Skeleton className="h-8 w-64 rounded-md" />
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <Skeleton className="mb-4 h-5 w-32 rounded-md" />
          <div className="space-y-3">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-10 w-full rounded-md" />
            ))}
          </div>
        </Card>
        <Card>
          <Skeleton className="mb-4 h-5 w-24 rounded-md" />
          <div className="space-y-3">
            {Array.from({ length: 3 }).map((_, i) => (
              <Skeleton key={i} className="h-8 w-full rounded-md" />
            ))}
          </div>
        </Card>
      </div>
    </div>
  );
}

export function OrderDetailPage() {
  const { slug } = useParams({ strict: false });
  const id = String(slug ?? "");
  const qc = useQueryClient();
  const [feedback, setFeedback] = useState<
    { kind: "success" | "error"; message: string } | null
  >(null);
  const [note, setNote] = useState("");

  const orderQuery = useQuery({
    queryKey: ["orders", id],
    queryFn: () => api.order(id),
    enabled: !!id,
  });

  const transition = useMutation({
    mutationFn: (to: OrderStatus) => api.transitionOrder(id, to),
    onSuccess: (updated: Order, to) => {
      qc.setQueryData(["orders", id], updated);
      qc.invalidateQueries({ queryKey: ["orders"] });
      setFeedback({ kind: "success", message: `Order moved to "${to}".` });
    },
    onError: (err: unknown) => {
      const message =
        err instanceof ApiError ? err.message : "Transition failed. Please retry.";
      setFeedback({ kind: "error", message });
    },
  });
  const addNote = useMutation({
    mutationFn: () => api.addOrderNote(id, note),
    onSuccess: (updated: Order) => {
      qc.setQueryData(["orders", id], updated);
      setNote("");
      setFeedback({ kind: "success", message: "Internal note added." });
    },
    onError: (err: unknown) => {
      setFeedback({ kind: "error", message: err instanceof ApiError ? err.message : "Unable to add note." });
    },
  });

  if (!id) {
    return <EmptyState title="No order selected" hint="Pick an order from the list to inspect it." />;
  }

  if (orderQuery.isLoading) return <DetailSkeleton />;

  if (orderQuery.isError) {
    const err = orderQuery.error;
    const msg = err instanceof ApiError ? err.message : "Unable to load this order.";
    return (
      <Card className="space-y-4">
        <div>
          <p className="text-sm font-medium text-destructive">Failed to load order</p>
          <p className="text-sm text-muted-foreground">{msg}</p>
        </div>
        <Button variant="secondary" size="sm" onClick={() => orderQuery.refetch()}>
          Retry
        </Button>
      </Card>
    );
  }

  const order = orderQuery.data;
  if (!order) {
    return <EmptyState title="Order not found" hint="It may have been removed or the link is stale." />;
  }

  const next = NEXT[order.status];
  const canCancel = CANCELLABLE.includes(order.status);
  const pending = transition.isPending;
  const linesTotal = order.lines.reduce((acc, l) => acc + l.unit_price.amount * l.qty, 0);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="space-y-1">
          <Link
            to="/orders"
            className="text-xs text-muted-foreground hover:text-foreground"
          >
            &larr; Back to orders
          </Link>
          <div className="flex items-center gap-3">
            <h1 className="text-2xl font-semibold tracking-tight">Order {order.number}</h1>
            <Badge tone={statusTone(order.status)}>{order.status}</Badge>
          </div>
          <p className="text-sm text-muted-foreground">
            Placed {new Date(order.placed_at).toLocaleString()}
          </p>
        </div>
        <div className="text-right">
          <p className="text-xs text-muted-foreground">Order total</p>
          <p className="text-2xl font-semibold tracking-tight">{formatMoney(order.total)}</p>
        </div>
      </div>

      {/* Fulfillment console */}
      <Card className="space-y-4">
        <div className="flex items-center justify-between">
          <p className="text-sm font-medium">Fulfillment</p>
          <span className="font-mono text-xs text-muted-foreground">{order.id}</span>
        </div>
        <div className="flex flex-wrap gap-2">
          {next ? (
            <Button
              variant="primary"
              size="sm"
              loading={pending}
              disabled={pending}
              onClick={() => transition.mutate(next)}
            >
              {ACTION_LABEL[next]}
            </Button>
          ) : (
            <span className="text-sm text-muted-foreground">
              No further forward transitions available.
            </span>
          )}
          <Button
            variant="destructive"
            size="sm"
            loading={pending && transition.variables === "cancelled"}
            disabled={!canCancel || pending}
            onClick={() => transition.mutate("cancelled")}
          >
            Cancel order
          </Button>
        </div>

        {feedback && (
          <motion.p
            key={feedback.message}
            initial={{ opacity: 0, y: -4 }}
            animate={{ opacity: 1, y: 0 }}
            className={cn(
              "text-sm",
              feedback.kind === "success" ? "text-success" : "text-destructive",
            )}
            role="status"
          >
            {feedback.message}
          </motion.p>
        )}
        <form
          className="flex flex-col gap-2 border-t border-border pt-4 sm:flex-row"
          onSubmit={(e) => { e.preventDefault(); if (note.trim()) addNote.mutate(); }}
        >
          <input
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="Add an internal fulfillment note"
            className="h-9 flex-1 rounded-md border border-border bg-background px-3 text-sm"
          />
          <Button size="sm" variant="secondary" loading={addNote.isPending} disabled={!note.trim()}>
            Add note
          </Button>
        </form>
      </Card>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        {/* Line items + totals */}
        <Card className="lg:col-span-2">
          <p className="mb-4 text-sm font-medium">Line items</p>
          {order.lines.length === 0 ? (
            <EmptyState title="No line items" hint="This order has no associated SKUs." />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-border text-left text-xs text-muted-foreground">
                    <th className="pb-2 font-medium">Item</th>
                    <th className="pb-2 font-medium">SKU</th>
                    <th className="pb-2 text-right font-medium">Qty</th>
                    <th className="pb-2 text-right font-medium">Unit</th>
                    <th className="pb-2 text-right font-medium">Line total</th>
                  </tr>
                </thead>
                <tbody>
                  {order.lines.map((line, i) => (
                    <tr key={`${line.sku}-${i}`} className="border-b border-border last:border-0">
                      <td className="py-2.5 pr-2">{line.title}</td>
                      <td className="py-2.5 pr-2 font-mono text-xs text-muted-foreground">
                        {line.sku}
                      </td>
                      <td className="py-2.5 text-right tabular-nums">{line.qty}</td>
                      <td className="py-2.5 text-right tabular-nums">
                        {formatMoney(line.unit_price)}
                      </td>
                      <td className="py-2.5 text-right tabular-nums font-medium">
                        {formatMoney({
                          amount: line.unit_price.amount * line.qty,
                          currency: line.unit_price.currency,
                        })}
                      </td>
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr>
                    <td colSpan={4} className="pt-3 text-right text-muted-foreground">
                      Subtotal
                    </td>
                    <td className="pt-3 text-right tabular-nums">
                      {formatMoney({ amount: linesTotal, currency: order.total.currency })}
                    </td>
                  </tr>
                  <tr>
                    <td colSpan={4} className="pt-1 text-right text-sm font-medium">
                      Total
                    </td>
                    <td className="pt-1 text-right text-sm font-semibold tabular-nums">
                      {formatMoney(order.total)}
                    </td>
                  </tr>
                </tfoot>
              </table>
            </div>
          )}
        </Card>

        {/* Timeline */}
        <Card>
          <p className="mb-4 text-sm font-medium">Timeline</p>
          {order.timeline.length === 0 ? (
            <EmptyState title="No events yet" hint="Status changes will appear here." />
          ) : (
            <ol className="space-y-4">
              {order.timeline.map((event, i) => (
                <li key={i} className="relative pl-5">
                  <span
                    className="absolute left-0 top-1.5 h-2 w-2 rounded-full bg-primary"
                    aria-hidden
                  />
                  {i < order.timeline.length - 1 && (
                    <span
                      className="absolute left-[3px] top-3 h-full w-px bg-border"
                      aria-hidden
                    />
                  )}
                  <div className="flex items-center gap-2">
                    <Badge tone={statusTone(event.to_status)}>{event.to_status}</Badge>
                    {event.from_status && (
                      <span className="text-xs text-muted-foreground">
                        from {event.from_status}
                      </span>
                    )}
                  </div>
                  {event.note && (
                    <p className="mt-1 text-xs text-muted-foreground">{event.note}</p>
                  )}
                  <p className="mt-1 text-xs text-muted-foreground">
                    {new Date(event.created_at).toLocaleString()}
                  </p>
                </li>
              ))}
            </ol>
          )}
        </Card>
      </div>
    </div>
  );
}
