import { useQuery } from "@tanstack/react-query";
import {
  BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid,
} from "recharts";
import { motion } from "framer-motion";
import { Button, Card, Badge, Skeleton, EmptyState } from "@atlas/ui";
import { formatMoney } from "@atlas/utils";
import { api, ApiError } from "../lib/api";

function pct(n: number): string {
  return `${(n * 100).toFixed(1)}%`;
}

function trendTone(n: number): string {
  if (n > 0) return "text-success";
  if (n < 0) return "text-destructive";
  return "text-muted-foreground";
}

function Kpi({
  label,
  value,
  sub,
  subTone,
}: {
  label: string;
  value: string;
  sub?: string;
  subTone?: string;
}) {
  return (
    <Card>
      <p className="text-sm text-muted-foreground">{label}</p>
      <p className="mt-1 text-2xl font-semibold tracking-tight text-foreground">{value}</p>
      {sub && <p className={`mt-1 text-xs ${subTone ?? "text-muted-foreground"}`}>{sub}</p>}
    </Card>
  );
}

function KpiSkeleton() {
  return (
    <Card>
      <Skeleton className="h-4 w-24 rounded-md" />
      <Skeleton className="mt-2 h-7 w-28 rounded-md" />
      <Skeleton className="mt-2 h-3 w-16 rounded-md" />
    </Card>
  );
}

export function AnalyticsPage() {
  const { data, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ["analytics"],
    queryFn: () => api.analytics(),
  });

  return (
    <div className="space-y-8">
      <div className="flex items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">Analytics</h1>
          <p className="text-sm text-muted-foreground">Executive performance overview</p>
        </div>
        <Button
          variant="secondary"
          size="sm"
          onClick={() => refetch()}
          loading={isFetching}
        >
          Refresh
        </Button>
      </div>

      {isLoading ? (
        <>
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-5">
            {Array.from({ length: 5 }).map((_, i) => (
              <KpiSkeleton key={i} />
            ))}
          </div>
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <Card className="lg:col-span-2">
              <Skeleton className="mb-4 h-4 w-32 rounded-md" />
              <Skeleton className="h-[260px] w-full rounded-md" />
            </Card>
            <Card>
              <Skeleton className="mb-4 h-4 w-28 rounded-md" />
              <div className="space-y-3">
                {Array.from({ length: 5 }).map((_, i) => (
                  <Skeleton key={i} className="h-10 w-full rounded-md" />
                ))}
              </div>
            </Card>
          </div>
        </>
      ) : isError ? (
        <Card className="flex flex-col items-center gap-4 py-12 text-center">
          <p className="text-sm text-destructive">
            {error instanceof ApiError ? error.message : "Failed to load analytics."}
          </p>
          <Button variant="primary" size="sm" onClick={() => refetch()} loading={isFetching}>
            Retry
          </Button>
        </Card>
      ) : !data ? (
        <EmptyState title="No analytics available" hint="Data will appear once orders start flowing." />
      ) : (
        <>
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-5">
            <Kpi label="Revenue" value={formatMoney(data.revenue)} />
            <Kpi label="Orders" value={data.orders.toLocaleString()} />
            <Kpi label="Avg order value" value={formatMoney(data.aov)} />
            <Kpi label="Return rate" value={pct(data.return_rate)} />
            <Kpi
              label="Customer growth"
              value={pct(data.customer_growth)}
              sub={data.customer_growth >= 0 ? "▲ vs prior period" : "▼ vs prior period"}
              subTone={trendTone(data.customer_growth)}
            />
          </div>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            <Card className="lg:col-span-2">
              <p className="mb-4 text-sm font-medium text-foreground">Top products by units sold</p>
              {(data.top_products ?? []).length === 0 ? (
                <EmptyState title="No product sales yet" hint="Top sellers will show up here." />
              ) : (
                <ResponsiveContainer width="100%" height={260}>
                  <BarChart data={data.top_products ?? []} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke="hsl(var(--border))" vertical={false} />
                    <XAxis
                      dataKey="title"
                      stroke="hsl(var(--muted-foreground))"
                      fontSize={12}
                      tickLine={false}
                      interval={0}
                    />
                    <YAxis
                      stroke="hsl(var(--muted-foreground))"
                      fontSize={12}
                      tickLine={false}
                      allowDecimals={false}
                    />
                    <Tooltip
                      cursor={{ fill: "hsl(var(--muted))" }}
                      contentStyle={{
                        background: "hsl(var(--background))",
                        border: "1px solid hsl(var(--border))",
                        borderRadius: "0.5rem",
                        color: "hsl(var(--foreground))",
                        fontSize: 12,
                      }}
                    />
                    <Bar dataKey="units" fill="hsl(var(--primary))" radius={[4, 4, 0, 0]} maxBarSize={56} />
                  </BarChart>
                </ResponsiveContainer>
              )}
            </Card>

            <Card>
              <p className="mb-4 text-sm font-medium text-foreground">Low inventory</p>
              {(data.low_inventory_products ?? []).length === 0 ? (
                <EmptyState title="Inventory healthy" hint="No SKUs below threshold." />
              ) : (
                <ul className="space-y-2">
                  {(data.low_inventory_products ?? []).map((p) => (
                    <motion.li
                      key={p.sku}
                      initial={{ opacity: 0, y: 4 }}
                      animate={{ opacity: 1, y: 0 }}
                      className="flex items-center justify-between rounded-md border border-border bg-muted px-3 py-2"
                    >
                      <span className="font-mono text-xs text-foreground">{p.sku}</span>
                      <Badge tone={p.available === 0 ? "danger" : "warning"}>
                        {p.available === 0 ? "Out of stock" : `${p.available} left`}
                      </Badge>
                    </motion.li>
                  ))}
                </ul>
              )}
            </Card>
          </div>
        </>
      )}
    </div>
  );
}
