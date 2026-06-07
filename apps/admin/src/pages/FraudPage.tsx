import { useState, Fragment } from "react";
import { useQuery } from "@tanstack/react-query";
import type { FraudScore } from "@atlas/types";
import { Button, Card, Badge, Skeleton, EmptyState } from "@atlas/ui";
import { cn } from "@atlas/utils";
import { api } from "../lib/api";

type LevelFilter = "all" | "low" | "medium" | "high";

const FILTERS: { value: LevelFilter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "high", label: "High" },
  { value: "medium", label: "Medium" },
  { value: "low", label: "Low" },
];

const LEVEL_TONE: Record<FraudScore["level"], "danger" | "warning" | "success"> = {
  high: "danger",
  medium: "warning",
  low: "success",
};

function pct(score: number): string {
  // score is expected as a 0..1 ratio; clamp + render as a percentage.
  const ratio = score <= 1 ? score : score / 100;
  return `${Math.round(Math.max(0, Math.min(1, ratio)) * 100)}%`;
}

function KpiCard({
  label,
  value,
  tone,
}: {
  label: string;
  value: number;
  tone?: "danger" | "warning" | "success";
}) {
  return (
    <Card>
      <p className="text-sm text-muted-foreground">{label}</p>
      <p
        className={cn(
          "mt-1 text-2xl font-semibold tracking-tight",
          tone === "danger" && "text-destructive",
          tone === "warning" && "text-warning",
          tone === "success" && "text-success",
        )}
      >
        {value}
      </p>
    </Card>
  );
}

function ScoreRow({ score }: { score: FraudScore }) {
  const [open, setOpen] = useState(false);
  const signals = score.signals ?? [];
  const hasSignals = signals.length > 0;

  return (
    <Fragment>
      <tr className="border-b border-border">
        <td className="px-4 py-3 font-mono text-xs">{score.order_id}</td>
        <td className="px-4 py-3 font-medium tabular-nums">{pct(score.score)}</td>
        <td className="px-4 py-3">
          <Badge tone={LEVEL_TONE[score.level]}>{score.level}</Badge>
        </td>
        <td className="px-4 py-3 text-right">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setOpen((o) => !o)}
            disabled={!hasSignals}
            aria-expanded={open}
          >
            {hasSignals
              ? open
                ? "Hide signals"
                : `Signals (${signals.length})`
              : "No signals"}
          </Button>
        </td>
      </tr>
      {open && hasSignals && (
        <tr className="border-b border-border bg-muted">
          <td colSpan={4} className="px-4 py-3">
            <ul className="space-y-2">
              {signals.map((s, i) => (
                <li
                  key={`${s.code}-${i}`}
                  className="flex items-start justify-between gap-4 rounded-md border border-border bg-background px-3 py-2"
                >
                  <div className="min-w-0">
                    <p className="font-mono text-xs font-medium">{s.code}</p>
                    <p className="mt-0.5 text-sm text-muted-foreground">{s.detail}</p>
                  </div>
                  <span className="shrink-0 text-sm font-medium tabular-nums text-foreground">
                    {s.weight > 0 ? `+${s.weight}` : s.weight}
                  </span>
                </li>
              ))}
            </ul>
          </td>
        </tr>
      )}
    </Fragment>
  );
}

export function FraudPage() {
  const [level, setLevel] = useState<LevelFilter>("all");

  const query = useQuery({
    queryKey: ["fraud-scores", level],
    queryFn: () => api.fraudScores(level === "all" ? undefined : level),
  });

  const scores = query.data ?? [];
  const counts = {
    high: scores.filter((s) => s.level === "high").length,
    medium: scores.filter((s) => s.level === "medium").length,
    low: scores.filter((s) => s.level === "low").length,
  };

  return (
    <div className="space-y-8">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Fraud Monitoring</h1>
          <p className="text-sm text-muted-foreground">
            Risk scores and signals across recent orders
          </p>
        </div>
        <div className="flex gap-1 rounded-lg border border-border bg-muted p-1">
          {FILTERS.map((f) => (
            <Button
              key={f.value}
              size="sm"
              variant={level === f.value ? "primary" : "ghost"}
              onClick={() => setLevel(f.value)}
            >
              {f.label}
            </Button>
          ))}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <KpiCard label="High risk" value={counts.high} tone="danger" />
        <KpiCard label="Medium risk" value={counts.medium} tone="warning" />
        <KpiCard label="Low risk" value={counts.low} tone="success" />
      </div>

      <Card>
        {query.isLoading ? (
          <div className="space-y-3">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-10 w-full rounded-md" />
            ))}
          </div>
        ) : query.isError ? (
          <div className="flex flex-col items-center gap-3 py-10 text-center">
            <p className="text-sm text-destructive">
              Failed to load fraud scores. Please try again.
            </p>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => query.refetch()}
              loading={query.isFetching}
            >
              Retry
            </Button>
          </div>
        ) : scores.length === 0 ? (
          <EmptyState
            title="No fraud scores"
            hint={
              level === "all"
                ? "No orders have been scored yet."
                : `No ${level}-risk orders found.`
            }
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead>
                <tr className="border-b border-border text-xs text-muted-foreground">
                  <th className="px-4 py-2 font-medium">Order</th>
                  <th className="px-4 py-2 font-medium">Score</th>
                  <th className="px-4 py-2 font-medium">Level</th>
                  <th className="px-4 py-2" />
                </tr>
              </thead>
              <tbody>
                {scores.map((s) => (
                  <ScoreRow key={s.order_id} score={s} />
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
