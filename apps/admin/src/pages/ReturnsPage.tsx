import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Badge, Button, Card, EmptyState, Input, Skeleton } from "@atlas/ui";
import { api, ApiError, type ReturnRequest } from "../lib/api";

const CURRENCIES = ["USD", "EUR", "GBP", "MXN", "CAD"] as const;
const STATUS_TONE: Record<string, "neutral" | "success" | "warning" | "danger" | "info"> = {
  requested: "info", approved: "warning", refunded: "success", rejected: "danger", closed: "neutral",
};

function errMessage(error: unknown, fallback: string) {
  return error instanceof ApiError || error instanceof Error ? error.message : fallback;
}

export function ReturnsPage() {
  const qc = useQueryClient();
  const [status, setStatus] = useState("");
  const [selected, setSelected] = useState<ReturnRequest | null>(null);
  const [amount, setAmount] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [feedback, setFeedback] = useState<string | null>(null);
  const query = useQuery({ queryKey: ["returns", status], queryFn: () => api.returns(status || undefined) });

  const refresh = async () => {
    await qc.invalidateQueries({ queryKey: ["returns"] });
    setSelected(null);
  };
  const approve = useMutation({
    mutationFn: () => api.approveReturn(selected!.id, Math.round(Number(amount) * 100), currency),
    onSuccess: async () => { setFeedback("Return approved. It is ready for refund."); await refresh(); },
    onError: (error) => setFeedback(errMessage(error, "Unable to approve return.")),
  });
  const reject = useMutation({
    mutationFn: () => api.rejectReturn(selected!.id),
    onSuccess: async () => { setFeedback("Return rejected."); await refresh(); },
    onError: (error) => setFeedback(errMessage(error, "Unable to reject return.")),
  });
  const refund = useMutation({
    mutationFn: () => api.refundReturn(selected!.id),
    onSuccess: async () => { setFeedback("Refund issued and restock recorded."); await refresh(); },
    onError: (error) => setFeedback(errMessage(error, "Unable to issue refund.")),
  });
  const pending = approve.isPending || reject.isPending || refund.isPending;
  const approveValid = Number.isFinite(Number(amount)) && Number(amount) > 0;

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Returns</h1>
          <p className="text-sm text-muted-foreground">Review requests, approve refunds, and keep a complete history.</p>
        </div>
        <label className="space-y-1 text-xs text-muted-foreground">
          <span className="block">Status</span>
          <select value={status} onChange={(event) => setStatus(event.target.value)} className="rounded-md border border-border bg-background px-3 py-2 text-sm text-foreground">
            <option value="">All returns</option>
            <option value="requested">Requested</option>
            <option value="approved">Approved</option>
            <option value="refunded">Refunded</option>
            <option value="rejected">Rejected</option>
          </select>
        </label>
      </header>

      {feedback && <p className="text-sm text-primary">{feedback}</p>}

      <Card className="overflow-hidden p-0">
        {query.isLoading ? <Skeleton className="h-72 w-full" /> : query.isError ? (
          <p className="p-6 text-sm text-destructive">Unable to load returns.</p>
        ) : (query.data?.items.length ?? 0) === 0 ? (
          <div className="p-10"><EmptyState title="No returns found" hint="Customer requests will appear here automatically." /></div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead><tr className="border-b border-border bg-muted text-left text-xs uppercase tracking-wide text-muted-foreground"><th className="px-4 py-3">Order</th><th className="px-4 py-3">Reason</th><th className="px-4 py-3">Status</th><th className="px-4 py-3">Requested</th><th className="px-4 py-3 text-right">Action</th></tr></thead>
              <tbody>{query.data?.items.map((item) => (
                <tr key={item.id} className="border-b border-border last:border-0">
                  <td className="px-4 py-3 font-medium">{item.order_number || item.order_id}</td>
                  <td className="px-4 py-3 text-muted-foreground">{item.reason}</td>
                  <td className="px-4 py-3"><Badge tone={STATUS_TONE[item.status] ?? "neutral"}>{item.status}</Badge></td>
                  <td className="px-4 py-3 text-muted-foreground">{formatDate(item.created_at)}</td>
                  <td className="px-4 py-3 text-right"><Button size="sm" variant="secondary" onClick={() => { setSelected(item); setAmount(item.refund_amount ? String(item.refund_amount / 100) : ""); setCurrency(item.currency || "USD"); setFeedback(null); }}>Review</Button></td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </Card>

      {selected && (
        <Card className="space-y-5 border-primary/40">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div><h2 className="font-semibold">Return for {selected.order_number || selected.order_id}</h2><p className="text-sm text-muted-foreground">{selected.reason}</p></div>
            <Badge tone={STATUS_TONE[selected.status] ?? "neutral"}>{selected.status}</Badge>
          </div>
          {selected.status === "requested" && (
            <div className="flex flex-wrap items-end gap-3">
              <label className="space-y-1"><span className="block text-xs text-muted-foreground">Refund amount</span><Input type="number" min="0.01" step="0.01" value={amount} onChange={(event) => setAmount(event.target.value)} className="w-40" placeholder="0.00" /></label>
              <label className="space-y-1"><span className="block text-xs text-muted-foreground">Currency</span><select value={currency} onChange={(event) => setCurrency(event.target.value)} className="h-10 rounded-md border border-border bg-background px-3 text-sm">{CURRENCIES.map((item) => <option key={item}>{item}</option>)}</select></label>
              <Button onClick={() => approve.mutate()} disabled={!approveValid || pending} loading={approve.isPending}>Approve</Button>
              <Button variant="destructive" onClick={() => reject.mutate()} disabled={pending} loading={reject.isPending}>Reject</Button>
            </div>
          )}
          {selected.status === "approved" && <Button onClick={() => refund.mutate()} loading={refund.isPending} disabled={pending}>Issue refund and restock</Button>}
          {(selected.status === "refunded" || selected.status === "rejected") && <p className="text-sm text-muted-foreground">This return is complete and remains available as operational history.</p>}
          <Button variant="ghost" size="sm" onClick={() => setSelected(null)}>Close review</Button>
        </Card>
      )}
    </div>
  );
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleString(undefined, { month: "short", day: "numeric", year: "numeric", hour: "2-digit", minute: "2-digit" });
}
