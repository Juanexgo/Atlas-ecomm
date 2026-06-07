import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { motion } from "framer-motion";
import { Link, useParams } from "@tanstack/react-router";
import { Card, Button, Badge, Skeleton, EmptyState } from "@atlas/ui";
import { formatMoney, cn } from "@atlas/utils";
import type { Order, OrderStatus, OrderEvent } from "@atlas/types";
import { api, ApiError } from "../lib/api";

const STATUS_TONE: Record<OrderStatus, "neutral" | "success" | "warning" | "danger" | "info"> = {
  created: "neutral",
  processing: "neutral",
  packed: "neutral",
  shipped: "info",
  delivered: "success",
  returned: "danger",
  cancelled: "danger",
};

function statusTone(status: OrderStatus) {
  return STATUS_TONE[status] ?? "neutral";
}

function statusLabel(status: OrderStatus) {
  return status.charAt(0).toUpperCase() + status.slice(1);
}

function formatDate(iso: string) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

export function OrderTrackingPage() {
  const { slug } = useParams({ strict: false }) as { slug?: string };
  const orderId = slug ?? "";
  const queryClient = useQueryClient();

  const query = useQuery({
    queryKey: ["order", orderId],
    queryFn: () => api.order(orderId),
    enabled: orderId.length > 0,
  });

  const requestReturn = useMutation({
    mutationFn: async (vars: { reason: string }) => {
      const order = query.data;
      if (!order) throw new Error("Order not loaded.");
      return api.requestReturn(
        order.id,
        vars.reason,
        order.lines.map((l) => ({ order_line_id: l.id, qty: l.qty, restock: true })),
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["order", orderId] });
    },
  });

  const onRequestReturn = () => {
    const reason = window.prompt("What's the reason for your return?");
    if (reason == null) return;
    const trimmed = reason.trim();
    if (!trimmed) return;
    requestReturn.mutate({ reason: trimmed });
  };

  return (
    <div className="mx-auto max-w-3xl space-y-8 py-6">
      <div className="flex items-center justify-between">
        <Link to="/" className="text-sm text-muted-foreground transition-colors hover:text-foreground">
          ← Back to store
        </Link>
      </div>

      {query.isLoading ? (
        <OrderSkeleton />
      ) : query.isError ? (
        <Card className="space-y-4">
          <div className="space-y-1">
            <h2 className="text-lg font-semibold tracking-tight text-destructive">
              We couldn&apos;t load this order
            </h2>
            <p className="text-sm text-muted-foreground">
              {query.error instanceof ApiError
                ? query.error.message || "The order could not be found."
                : "Something went wrong while fetching your order."}
            </p>
          </div>
          <Button variant="secondary" onClick={() => query.refetch()} loading={query.isFetching}>
            Try again
          </Button>
        </Card>
      ) : !query.data ? (
        <EmptyState title="Order not found" hint="We couldn't find an order with that reference." />
      ) : (
        <OrderDetail
          order={query.data}
          onRequestReturn={onRequestReturn}
          returnPending={requestReturn.isPending}
          returnError={
            requestReturn.error
              ? requestReturn.error instanceof ApiError
                ? requestReturn.error.message || "Your return request could not be submitted."
                : "Your return request could not be submitted."
              : null
          }
          returnSubmitted={requestReturn.isSuccess}
        />
      )}
    </div>
  );
}

function OrderDetail({
  order,
  onRequestReturn,
  returnPending,
  returnError,
  returnSubmitted,
}: {
  order: Order;
  onRequestReturn: () => void;
  returnPending: boolean;
  returnError: string | null;
  returnSubmitted: boolean;
}) {
  const canReturn = order.status === "delivered";

  return (
    <motion.div
      initial={{ opacity: 0, y: 12 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.3, ease: "easeOut" }}
      className="space-y-8"
    >
      <header className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="space-y-1">
          <p className="text-sm text-muted-foreground">Order</p>
          <h1 className="text-3xl font-semibold tracking-tight">{order.number}</h1>
          <p className="text-sm text-muted-foreground">Placed {formatDate(order.placed_at)}</p>
        </div>
        <Badge tone={statusTone(order.status)}>{statusLabel(order.status)}</Badge>
      </header>

      <Card className="space-y-5">
        <h2 className="text-lg font-semibold tracking-tight">Items</h2>
        {order.lines.length === 0 ? (
          <EmptyState title="No items" hint="This order has no line items." />
        ) : (
          <ul className="divide-y divide-border">
            {order.lines.map((line, i) => (
              <li key={`${line.sku}-${i}`} className="flex items-start justify-between gap-4 py-3 first:pt-0 last:pb-0">
                <div className="min-w-0 space-y-0.5">
                  <p className="truncate font-medium text-foreground">{line.title}</p>
                  <p className="text-sm text-muted-foreground">
                    {line.sku} · Qty {line.qty}
                  </p>
                </div>
                <p className="shrink-0 font-medium tabular-nums text-foreground">
                  {formatMoney({
                    amount: line.unit_price.amount * line.qty,
                    currency: line.unit_price.currency,
                  })}
                </p>
              </li>
            ))}
          </ul>
        )}
        <div className="flex items-center justify-between border-t border-border pt-4">
          <span className="text-sm font-medium text-muted-foreground">Total</span>
          <span className="text-lg font-semibold tabular-nums text-foreground">
            {formatMoney(order.total)}
          </span>
        </div>
      </Card>

      <Card className="space-y-5">
        <h2 className="text-lg font-semibold tracking-tight">Tracking</h2>
        {order.timeline.length === 0 ? (
          <EmptyState title="No updates yet" hint="Tracking events will appear here as your order progresses." />
        ) : (
          <Timeline events={order.timeline} />
        )}
      </Card>

      {canReturn && (
        <Card className="space-y-4">
          <div className="space-y-1">
            <h2 className="text-lg font-semibold tracking-tight">Return this order</h2>
            <p className="text-sm text-muted-foreground">
              Not quite right? Request a return and we&apos;ll guide you through the next steps.
            </p>
          </div>
          {returnSubmitted ? (
            <p className="text-sm text-success">
              Your return request has been submitted. We&apos;ll be in touch shortly.
            </p>
          ) : (
            <div className="space-y-3">
              <Button variant="secondary" onClick={onRequestReturn} loading={returnPending}>
                Request return
              </Button>
              {returnError && <p className="text-sm text-destructive">{returnError}</p>}
            </div>
          )}
        </Card>
      )}
    </motion.div>
  );
}

function Timeline({ events }: { events: OrderEvent[] }) {
  const ordered = [...events].sort(
    (a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime(),
  );
  return (
    <ol className="relative space-y-6">
      {ordered.map((event, i) => {
        const isLatest = i === 0;
        return (
          <li key={`${event.created_at}-${event.to_status}-${i}`} className="relative flex gap-4">
            <div className="relative flex flex-col items-center">
              <span
                className={cn(
                  "z-10 mt-1 h-3 w-3 rounded-full border-2 border-background",
                  isLatest ? "bg-primary" : "bg-muted",
                )}
              />
              {i < ordered.length - 1 && (
                <span className="absolute top-4 h-[calc(100%+0.75rem)] w-px bg-border" aria-hidden />
              )}
            </div>
            <div className="flex-1 space-y-1 pb-1">
              <div className="flex flex-wrap items-center gap-2">
                {event.from_status && (
                  <>
                    <Badge tone={statusTone(event.from_status)}>
                      {statusLabel(event.from_status)}
                    </Badge>
                    <span className="text-muted-foreground">→</span>
                  </>
                )}
                <Badge tone={statusTone(event.to_status)}>{statusLabel(event.to_status)}</Badge>
              </div>
              {event.note && <p className="text-sm text-foreground">{event.note}</p>}
              <p className="text-xs text-muted-foreground">{formatDate(event.created_at)}</p>
            </div>
          </li>
        );
      })}
    </ol>
  );
}

function OrderSkeleton() {
  return (
    <div className="space-y-8">
      <div className="space-y-2">
        <Skeleton className="h-4 w-16" />
        <Skeleton className="h-9 w-48" />
        <Skeleton className="h-4 w-40" />
      </div>
      <Card className="space-y-4">
        <Skeleton className="h-5 w-24" />
        {[0, 1, 2].map((i) => (
          <div key={i} className="flex items-center justify-between">
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-4 w-16" />
          </div>
        ))}
      </Card>
      <Card className="space-y-4">
        <Skeleton className="h-5 w-24" />
        {[0, 1, 2].map((i) => (
          <div key={i} className="flex gap-4">
            <Skeleton className="h-3 w-3 rounded-full" />
            <Skeleton className="h-4 w-56" />
          </div>
        ))}
      </Card>
    </div>
  );
}
