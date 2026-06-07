import { useCallback, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Badge, Card, Skeleton } from "@atlas/ui";
import { cn, formatMoney } from "@atlas/utils";
import { useRealtime, type RealtimeEvent } from "../lib/useRealtime";
import { api } from "../lib/api";

function Kpi({
  label,
  value,
  sub,
  loading,
  tone = "neutral",
}: {
  label: string;
  value: string;
  sub?: string;
  loading?: boolean;
  tone?: "neutral" | "success" | "warning" | "danger";
}) {
  return (
    <Card className="overflow-hidden">
      <p className="text-sm text-muted-foreground">{label}</p>
      {loading ? (
        <Skeleton className="mt-2 h-7 w-24" />
      ) : (
        <p
          className={cn(
            "mt-1 text-2xl font-semibold tracking-tight",
            tone === "success" && "text-success",
            tone === "warning" && "text-warning",
            tone === "danger" && "text-destructive",
          )}
        >
          {value}
        </p>
      )}
      {sub && <p className="mt-1 text-xs text-muted-foreground">{sub}</p>}
    </Card>
  );
}

function pct(n: number): string {
  return `${(n * 100).toFixed(1)}%`;
}

function formatTopic(topic: string): string {
  return topic.replaceAll(".", " / ");
}

export function Dashboard() {
  const [feed, setFeed] = useState<RealtimeEvent[]>([]);
  const analytics = useQuery({ queryKey: ["analytics"], queryFn: () => api.analytics() });
  const onRealtime = useCallback((event: RealtimeEvent) => {
    setFeed((current) => [event, ...current].slice(0, 20));
  }, []);
  useRealtime(onRealtime);

  const data = analytics.data;
  const lowStock = data?.low_inventory_products ?? [];
  const topProducts = data?.top_products ?? [];
  const returnRate = pct(data?.return_rate ?? 0);
  const customerGrowth = pct(data?.customer_growth ?? 0);
  const healthScore = data
    ? Math.max(62, 100 - lowStock.length * 4 - Math.round((data.return_rate ?? 0) * 100))
    : 0;
  const opsTone = healthScore >= 90 ? "success" : healthScore >= 75 ? "warning" : "danger";
  const maxUnits = Math.max(1, ...topProducts.map((p) => p.units));

  return (
    <div className="space-y-8">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Command Center</h1>
          <p className="text-sm text-muted-foreground">Live operational overview</p>
        </div>
        <Badge tone={feed.length > 0 ? "success" : "info"}>
          {feed.length > 0 ? "Realtime active" : "Listening"}
        </Badge>
      </div>

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-5">
        <Kpi label="Revenue" value={data ? formatMoney(data.revenue) : "—"} loading={analytics.isLoading} />
        <Kpi label="Orders" value={data ? data.orders.toLocaleString() : "—"} loading={analytics.isLoading} />
        <Kpi label="Avg order value" value={data ? formatMoney(data.aov) : "—"} loading={analytics.isLoading} />
        <Kpi label="Return rate" value={data ? returnRate : "—"} loading={analytics.isLoading} />
        <Kpi
          label="Ops health"
          value={data ? `${healthScore}%` : "—"}
          sub={lowStock.length > 0 ? `${lowStock.length} SKU alerts` : "No inventory alerts"}
          loading={analytics.isLoading}
          tone={opsTone}
        />
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <div className="mb-5 flex items-center justify-between gap-3">
            <div>
              <p className="text-sm font-medium">Revenue movers</p>
              <p className="text-xs text-muted-foreground">Top products by units sold</p>
            </div>
            <Badge tone={topProducts.length > 0 ? "info" : "neutral"}>
              {topProducts.length > 0 ? `${topProducts.length} leaders` : "No sales yet"}
            </Badge>
          </div>
          {analytics.isLoading ? (
            <div className="space-y-3">
              {Array.from({ length: 5 }).map((_, index) => <Skeleton key={index} className="h-10 w-full" />)}
            </div>
          ) : analytics.isError ? (
            <p className="text-sm text-destructive">Unable to load the operational summary.</p>
          ) : topProducts.length === 0 ? (
            <p className="text-sm text-muted-foreground">Orders will populate this board as checkout activity lands.</p>
          ) : (
            <ul className="space-y-3">
              {topProducts.map((product, index) => (
                <li key={product.title} className="grid grid-cols-[2rem_1fr_auto] items-center gap-3">
                  <span className="text-xs font-semibold text-muted-foreground">{String(index + 1).padStart(2, "0")}</span>
                  <div className="min-w-0">
                    <div className="mb-1 flex items-center justify-between gap-3">
                      <p className="truncate text-sm font-medium">{product.title}</p>
                      <span className="text-xs tabular-nums text-muted-foreground">{product.units} units</span>
                    </div>
                    <div className="h-2 overflow-hidden rounded-full bg-muted">
                      <div
                        className="h-full rounded-full bg-primary"
                        style={{ width: `${Math.max(8, (product.units / maxUnits) * 100)}%` }}
                      />
                    </div>
                  </div>
                  <Badge tone={index === 0 ? "success" : "neutral"}>{index === 0 ? "Lead" : "Move"}</Badge>
                </li>
              ))}
            </ul>
          )}
        </Card>

        <Card>
          <div className="mb-4 flex items-center justify-between gap-3">
            <p className="text-sm font-medium">Live event feed</p>
            <span className="h-2 w-2 rounded-full bg-success" />
          </div>
          {feed.length === 0 ? (
            <div className="space-y-3">
              <p className="text-sm text-muted-foreground">Waiting for events...</p>
              <div className="rounded-md border border-dashed border-border p-3 text-xs text-muted-foreground">
                Checkout, inventory, return, and fraud events stream here as they happen.
              </div>
            </div>
          ) : (
            <ul className="space-y-3 text-sm">
              {feed.slice(0, 6).map((e, i) => (
                <li key={`${e.topic}-${e.at}-${i}`} className="rounded-md border border-border bg-muted px-3 py-2">
                  <div className="flex items-center justify-between gap-3">
                    <span className="font-mono text-xs text-foreground">{formatTopic(e.topic)}</span>
                    <span className="shrink-0 text-xs text-muted-foreground">{new Date(e.at).toLocaleTimeString()}</span>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <div className="mb-4 flex items-center justify-between gap-3">
            <p className="text-sm font-medium">Inventory attention</p>
            <Badge tone={lowStock.length > 0 ? "warning" : "success"}>
              {lowStock.length > 0 ? `${lowStock.length} low-stock SKUs` : "Healthy"}
            </Badge>
          </div>
          {analytics.isLoading ? (
            <div className="space-y-3">
              {Array.from({ length: 3 }).map((_, index) => <Skeleton key={index} className="h-10 w-full" />)}
            </div>
          ) : analytics.isError ? (
            <p className="text-sm text-destructive">Unable to load inventory alerts.</p>
          ) : lowStock.length === 0 ? (
            <p className="text-sm text-muted-foreground">No products are below their reorder point.</p>
          ) : (
            <ul className="grid gap-2 sm:grid-cols-2">
              {lowStock.map((product) => (
                <li key={product.sku} className="flex items-center justify-between rounded-md border border-border bg-muted px-3 py-2">
                  <span className="font-mono text-xs">{product.sku}</span>
                  <Badge tone={product.available <= 3 ? "danger" : "warning"}>{product.available} left</Badge>
                </li>
              ))}
            </ul>
          )}
        </Card>

        <Card>
          <p className="text-sm font-medium">Customer pulse</p>
          {analytics.isLoading ? (
            <div className="mt-4 space-y-3">
              <Skeleton className="h-8 w-24" />
              <Skeleton className="h-3 w-full" />
            </div>
          ) : (
            <>
              <p className={cn("mt-3 text-3xl font-semibold tracking-tight", data && data.customer_growth >= 0 ? "text-success" : "text-destructive")}>
                {data ? customerGrowth : "—"}
              </p>
              <p className="mt-2 text-sm text-muted-foreground">
                New customer share across the active customer base.
              </p>
            </>
          )}
        </Card>
      </div>

      {data && (
        <p className="text-xs text-muted-foreground">
          Customer growth: <span className={data.customer_growth >= 0 ? "text-success" : "text-destructive"}>{customerGrowth}</span>
        </p>
      )}
    </div>
  );
}
