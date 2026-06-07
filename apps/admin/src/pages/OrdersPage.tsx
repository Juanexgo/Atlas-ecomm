import { useState } from "react";
import { useQuery, keepPreviousData } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Button, Card, Badge, Skeleton, EmptyState } from "@atlas/ui";
import { formatMoney, cn } from "@atlas/utils";
import { api, ApiError } from "../lib/api";
import type { OrderListItem } from "../lib/api";

const STATUSES = [
  "all",
  "created",
  "processing",
  "packed",
  "shipped",
  "delivered",
  "returned",
  "cancelled",
] as const;
type StatusFilter = (typeof STATUSES)[number];

const STATUS_TONE: Record<string, "neutral" | "success" | "warning" | "danger" | "info"> = {
  created: "info",
  processing: "info",
  packed: "warning",
  shipped: "warning",
  delivered: "success",
  returned: "danger",
  cancelled: "danger",
};

function StatusBadge({ status }: { status: string }) {
  return <Badge tone={STATUS_TONE[status] ?? "neutral"}>{status}</Badge>;
}

function formatDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function SkeletonRows({ count = 8 }: { count?: number }) {
  return (
    <>
      {Array.from({ length: count }).map((_, i) => (
        <tr key={i} className="border-b border-border">
          <td className="px-4 py-3">
            <Skeleton className="h-4 w-24" />
          </td>
          <td className="px-4 py-3">
            <Skeleton className="h-5 w-20 rounded-md" />
          </td>
          <td className="px-4 py-3 text-right">
            <Skeleton className="ml-auto h-4 w-20" />
          </td>
          <td className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </td>
        </tr>
      ))}
    </>
  );
}

export function OrdersPage() {
  const [status, setStatus] = useState<StatusFilter>("all");
  const [page, setPage] = useState(1);

  const query = useQuery({
    queryKey: ["orders", status, page],
    queryFn: () => api.orders(status === "all" ? undefined : status, page),
    placeholderData: keepPreviousData,
  });

  const { data, isLoading, isError, error, isFetching, refetch } = query;

  const items: OrderListItem[] = data?.items ?? [];
  const meta = data?.page;
  const perPage = meta?.per_page ?? 0;
  const total = meta?.total ?? 0;
  const totalPages = perPage > 0 ? Math.max(1, Math.ceil(total / perPage)) : 1;
  const currentPage = meta?.page ?? page;
  const hasPrev = currentPage > 1;
  const hasNext = currentPage < totalPages;

  function changeStatus(next: StatusFilter) {
    setStatus(next);
    setPage(1);
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">Orders</h1>
          <p className="text-sm text-muted-foreground">
            Review, filter, and drill into customer orders.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <label htmlFor="status-filter" className="text-sm text-muted-foreground">
            Status
          </label>
          <select
            id="status-filter"
            value={status}
            onChange={(e) => changeStatus(e.target.value as StatusFilter)}
            className="rounded-md border border-border bg-background px-3 py-1.5 text-sm text-foreground"
          >
            {STATUSES.map((s) => (
              <option key={s} value={s}>
                {s === "all" ? "All statuses" : s.charAt(0).toUpperCase() + s.slice(1)}
              </option>
            ))}
          </select>
        </div>
      </div>

      <Card className="overflow-hidden p-0">
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-sm">
            <thead>
              <tr className="border-b border-border bg-muted text-left text-xs uppercase tracking-wide text-muted-foreground">
                <th className="px-4 py-3 font-medium">Order</th>
                <th className="px-4 py-3 font-medium">Status</th>
                <th className="px-4 py-3 text-right font-medium">Total</th>
                <th className="px-4 py-3 font-medium">Placed</th>
                <th className="px-4 py-3 text-right font-medium">Action</th>
              </tr>
            </thead>
            <tbody>
              {isLoading ? (
                <SkeletonRows />
              ) : isError ? (
                <tr>
                  <td colSpan={5} className="px-4 py-12">
                    <div className="flex flex-col items-center gap-3 text-center">
                      <p className="text-sm text-destructive">
                        {error instanceof ApiError
                          ? error.message
                          : "Failed to load orders."}
                      </p>
                      <Button variant="secondary" size="sm" onClick={() => refetch()}>
                        Retry
                      </Button>
                    </div>
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-4 py-12">
                    <EmptyState
                      title="No orders found"
                      hint={
                        status === "all"
                          ? "Orders will appear here once customers check out."
                          : `No orders with status "${status}".`
                      }
                    />
                  </td>
                </tr>
              ) : (
                items.map((order) => (
                  <tr
                    key={order.id}
                    className={cn(
                      "border-b border-border transition-colors last:border-b-0 hover:bg-muted",
                      isFetching && "opacity-60",
                    )}
                  >
                    <td className="px-4 py-3">
                      <Link
                        to={`/orders/${order.id}`}
                        className="font-medium text-primary hover:underline"
                      >
                        {order.number}
                      </Link>
                    </td>
                    <td className="px-4 py-3">
                      <StatusBadge status={order.status} />
                    </td>
                    <td className="px-4 py-3 text-right font-mono tabular-nums text-foreground">
                      {formatMoney(order.total)}
                    </td>
                    <td className="px-4 py-3 text-muted-foreground">
                      {formatDate(order.placed_at)}
                    </td>
                    <td className="px-4 py-3 text-right">
                      <Link to={`/orders/${order.id}`}><Button size="sm" variant="secondary">Manage</Button></Link>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        {!isLoading && !isError && items.length > 0 && (
          <div className="flex items-center justify-between border-t border-border px-4 py-3">
            <p className="text-xs text-muted-foreground">
              Page {currentPage} of {totalPages}
              {total > 0 && <span> · {total} orders</span>}
            </p>
            <div className="flex items-center gap-2">
              <Button
                variant="secondary"
                size="sm"
                disabled={!hasPrev || isFetching}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
              >
                Previous
              </Button>
              <Button
                variant="secondary"
                size="sm"
                disabled={!hasNext || isFetching}
                onClick={() => setPage((p) => p + 1)}
              >
                Next
              </Button>
            </div>
          </div>
        )}
      </Card>
    </div>
  );
}
