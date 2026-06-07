import { useQuery } from "@tanstack/react-query";
import { Badge, Button, Card, EmptyState, Skeleton } from "@atlas/ui";
import { api } from "../lib/api";

export function AuditPage() {
  const query = useQuery({ queryKey: ["audit"], queryFn: () => api.audit() });

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Audit history</h1>
          <p className="text-sm text-muted-foreground">Append-only operational events across identity, catalog, inventory, orders, and returns.</p>
        </div>
        <Button size="sm" variant="secondary" onClick={() => query.refetch()} loading={query.isFetching}>Refresh</Button>
      </header>
      <Card className="overflow-hidden p-0">
        {query.isLoading ? <Skeleton className="h-72 w-full" /> : query.isError ? (
          <p className="p-6 text-sm text-destructive">Unable to load the audit history.</p>
        ) : (query.data?.items.length ?? 0) === 0 ? (
          <div className="p-10"><EmptyState title="No audit events yet" hint="Operator and customer actions will appear here." /></div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead><tr className="border-b border-border bg-muted text-left text-xs uppercase tracking-wide text-muted-foreground"><th className="px-4 py-3">Event</th><th className="px-4 py-3">Entity</th><th className="px-4 py-3">Actor</th><th className="px-4 py-3">Metadata</th><th className="px-4 py-3">Time</th></tr></thead>
              <tbody>{query.data?.items.map((entry) => (
                <tr key={entry.id} className="border-b border-border last:border-0">
                  <td className="px-4 py-3"><Badge tone={entry.action.includes("received") || entry.action.includes("updated") ? "success" : "info"}>{entry.action}</Badge></td>
                  <td className="px-4 py-3"><p className="font-medium">{entry.entity_type}</p><p className="max-w-44 truncate font-mono text-xs text-muted-foreground">{entry.entity_id ?? "system"}</p></td>
                  <td className="px-4 py-3 text-muted-foreground">{entry.actor_email ?? "system"}</td>
                  <td className="px-4 py-3 font-mono text-xs text-muted-foreground">{formatMetadata(entry.metadata)}</td>
                  <td className="px-4 py-3 text-muted-foreground">{new Date(entry.created_at).toLocaleString()}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}

function formatMetadata(metadata: Record<string, unknown>) {
  const text = JSON.stringify(metadata);
  return text.length > 80 ? `${text.slice(0, 77)}...` : text;
}
