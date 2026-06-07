import { useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Badge, Button, Card, EmptyState, Input, Skeleton } from "@atlas/ui";
import { api, ApiError, type InventoryLevel } from "../lib/api";

export function InventoryPage() {
  const qc = useQueryClient();
  const [editing, setEditing] = useState<InventoryLevel | null>(null);
  const [delta, setDelta] = useState("");
  const [fromWarehouse, setFromWarehouse] = useState("");
  const [toWarehouse, setToWarehouse] = useState("");
  const [transferSKU, setTransferSKU] = useState("");
  const [transferQty, setTransferQty] = useState("");
  const [feedback, setFeedback] = useState<string | null>(null);
  const query = useQuery({ queryKey: ["inventory"], queryFn: () => api.inventory() });
  const warehouses = useQuery({ queryKey: ["warehouses"], queryFn: () => api.warehouses() });
  const transfers = useQuery({ queryKey: ["transfers"], queryFn: () => api.transfers() });
  const adjust = useMutation({
    mutationFn: ({ level, qty }: { level: InventoryLevel; qty: number }) =>
      api.adjustInventory(level.sku_id, level.warehouse_id, qty),
    onSuccess: () => {
      setDelta("");
      setEditing(null);
      setFeedback("Inventory adjustment recorded.");
      qc.invalidateQueries({ queryKey: ["inventory"] });
      qc.invalidateQueries({ queryKey: ["analytics"] });
    },
  });
  const createTransfer = useMutation({
    mutationFn: () => api.createTransfer({
      from_warehouse_id: fromWarehouse, to_warehouse_id: toWarehouse,
      sku_id: transferSKU, qty: Number(transferQty),
    }),
    onSuccess: () => {
      setTransferQty("");
      setFeedback("Transfer created. Stock is now in transit.");
      qc.invalidateQueries({ queryKey: ["inventory"] });
      qc.invalidateQueries({ queryKey: ["transfers"] });
    },
  });
  const receiveTransfer = useMutation({
    mutationFn: (id: string) => api.receiveTransfer(id),
    onSuccess: () => {
      setFeedback("Transfer received. Destination inventory updated.");
      qc.invalidateQueries({ queryKey: ["inventory"] });
      qc.invalidateQueries({ queryKey: ["transfers"] });
    },
  });

  const levels = query.data?.items ?? [];
  const warehouseItems = warehouses.data?.items ?? [];
  const transferItems = transfers.data?.items ?? [];
  const available = levels.reduce((sum, level) => sum + level.available, 0);
  const lowCount = levels.filter((level) => level.available <= level.reorder_point).length;
  const uniqueSKUs = levels.filter((level, index, all) => all.findIndex((item) => item.sku_id === level.sku_id) === index);
  const transferError = createTransfer.error instanceof ApiError
    ? createTransfer.error.message
    : receiveTransfer.error instanceof ApiError
      ? receiveTransfer.error.message
      : null;

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!editing) return;
    const qty = Number(delta);
    if (!Number.isInteger(qty) || qty === 0) {
      setFeedback("Enter a non-zero whole-number adjustment.");
      return;
    }
    setFeedback(null);
    adjust.mutate({ level: editing, qty });
  }

  const error = adjust.error instanceof ApiError ? adjust.error.message : adjust.isError ? "Unable to adjust inventory." : null;

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Inventory</h1>
          <p className="text-sm text-muted-foreground">Inspect every SKU and record physical stock adjustments.</p>
        </div>
        <Button variant="secondary" size="sm" onClick={() => query.refetch()} loading={query.isFetching}>Refresh</Button>
      </header>

      <div className="grid gap-4 sm:grid-cols-3">
        <Kpi label="Tracked SKUs" value={String(levels.length)} />
        <Kpi label="Available units" value={available.toLocaleString()} />
        <Kpi label="Need attention" value={String(lowCount)} tone={lowCount > 0 ? "text-warning" : "text-success"} />
      </div>

      {editing && (
        <Card className="space-y-4 border-primary/40">
          <div>
            <h2 className="font-semibold">Adjust {editing.sku}</h2>
            <p className="text-sm text-muted-foreground">{editing.product_title} · {editing.warehouse}</p>
          </div>
          <form className="flex flex-wrap items-end gap-3" onSubmit={submit}>
            <label className="space-y-1">
              <span className="block text-xs font-medium text-muted-foreground">Quantity delta</span>
              <Input className="w-40" type="number" step={1} value={delta} onChange={(e) => setDelta(e.target.value)} placeholder="+10 or -2" autoFocus />
            </label>
            <Button loading={adjust.isPending}>Record adjustment</Button>
            <Button type="button" variant="ghost" onClick={() => { setEditing(null); setDelta(""); }}>Cancel</Button>
          </form>
          <p className="text-xs text-muted-foreground">Use positive values for receipts and negative values for corrections.</p>
        </Card>
      )}

      {(feedback || error) && <p className={error ? "text-sm text-destructive" : "text-sm text-success"}>{error ?? feedback}</p>}

      <Card className="space-y-4">
        <div>
          <h2 className="font-semibold">Move inventory between warehouses</h2>
          <p className="text-sm text-muted-foreground">Create an in-transit movement, then confirm receipt at the destination.</p>
        </div>
        <div className="grid gap-3 md:grid-cols-5">
          <SelectField label="SKU" value={transferSKU} onChange={setTransferSKU}>
            <option value="">Select SKU</option>
            {uniqueSKUs.map((level) => <option key={level.sku_id} value={level.sku_id}>{level.sku}</option>)}
          </SelectField>
          <SelectField label="From" value={fromWarehouse} onChange={setFromWarehouse}>
            <option value="">Source</option>
            {warehouseItems.map((item) => <option key={item.id} value={item.id}>{item.code}</option>)}
          </SelectField>
          <SelectField label="To" value={toWarehouse} onChange={setToWarehouse}>
            <option value="">Destination</option>
            {warehouseItems.map((item) => <option key={item.id} value={item.id}>{item.code}</option>)}
          </SelectField>
          <label className="space-y-1"><span className="block text-xs font-medium text-muted-foreground">Quantity</span><Input type="number" min={1} step={1} value={transferQty} onChange={(event) => setTransferQty(event.target.value)} placeholder="10" /></label>
          <div className="flex items-end"><Button className="w-full" onClick={() => createTransfer.mutate()} loading={createTransfer.isPending} disabled={!transferSKU || !fromWarehouse || !toWarehouse || fromWarehouse === toWarehouse || Number(transferQty) <= 0}>Create transfer</Button></div>
        </div>
        {transferError && <p className="text-sm text-destructive">{transferError}</p>}
      </Card>

      <Card>
        {query.isLoading ? <Skeleton className="h-52 w-full" /> : query.isError ? (
          <p className="text-sm text-destructive">Unable to load inventory.</p>
        ) : levels.length === 0 ? (
          <EmptyState title="No inventory levels" hint="Publish a product with initial stock first." />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead><tr className="border-b border-border text-left text-xs uppercase tracking-wide text-muted-foreground"><th className="pb-3">Product</th><th className="pb-3">SKU</th><th className="pb-3">Warehouse</th><th className="pb-3 text-right">On hand</th><th className="pb-3 text-right">Held</th><th className="pb-3 text-right">Available</th><th className="pb-3 text-right">Action</th></tr></thead>
              <tbody>{levels.map((level) => {
                const low = level.available <= level.reorder_point;
                return <tr key={`${level.sku_id}-${level.warehouse_id}`} className="border-b border-border last:border-0">
                  <td className="py-3 pr-3 font-medium">{level.product_title}</td>
                  <td className="py-3 pr-3 font-mono text-xs">{level.sku}</td>
                  <td className="py-3 pr-3 text-muted-foreground">{level.warehouse}</td>
                  <td className="py-3 text-right tabular-nums">{level.on_hand}</td>
                  <td className="py-3 text-right tabular-nums">{level.held}</td>
                  <td className="py-3 text-right"><Badge tone={low ? "warning" : "success"}>{level.available}</Badge></td>
                  <td className="py-3 text-right"><Button size="sm" variant="secondary" onClick={() => { setEditing(level); setFeedback(null); }}>Adjust</Button></td>
                </tr>;
              })}</tbody>
            </table>
          </div>
        )}
      </Card>

      <Card>
        <h2 className="mb-4 font-semibold">Transfer history</h2>
        {transfers.isLoading ? <Skeleton className="h-32 w-full" /> : transferItems.length === 0 ? (
          <EmptyState title="No transfers yet" hint="Create the first warehouse movement above." />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead><tr className="border-b border-border text-left text-xs uppercase tracking-wide text-muted-foreground"><th className="pb-3">Route</th><th className="pb-3">SKU</th><th className="pb-3 text-right">Quantity</th><th className="pb-3">Status</th><th className="pb-3">Created</th><th className="pb-3 text-right">Action</th></tr></thead>
              <tbody>{transferItems.map((transfer) => (
                <tr key={transfer.id} className="border-b border-border last:border-0">
                  <td className="py-3 pr-3 font-medium">{transfer.from_warehouse.code} → {transfer.to_warehouse.code}</td>
                  <td className="py-3 pr-3 font-mono text-xs">{transfer.lines.map((line) => line.sku).join(", ")}</td>
                  <td className="py-3 text-right tabular-nums">{transfer.lines.reduce((sum, line) => sum + line.qty, 0)}</td>
                  <td className="py-3"><Badge tone={transfer.status === "received" ? "success" : "warning"}>{transfer.status}</Badge></td>
                  <td className="py-3 text-muted-foreground">{new Date(transfer.created_at).toLocaleDateString()}</td>
                  <td className="py-3 text-right">{transfer.status === "in_transit" ? <Button size="sm" variant="secondary" onClick={() => receiveTransfer.mutate(transfer.id)} loading={receiveTransfer.isPending && receiveTransfer.variables === transfer.id}>Receive</Button> : <span className="text-xs text-muted-foreground">Complete</span>}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}

function SelectField({ label, value, onChange, children }: { label: string; value: string; onChange: (value: string) => void; children: ReactNode }) {
  return <label className="space-y-1"><span className="block text-xs font-medium text-muted-foreground">{label}</span><select value={value} onChange={(event) => onChange(event.target.value)} className="h-10 w-full rounded-md border border-border bg-background px-3 text-sm text-foreground">{children}</select></label>;
}

function Kpi({ label, value, tone = "text-foreground" }: { label: string; value: string; tone?: string }) {
  return <Card><p className="text-sm text-muted-foreground">{label}</p><p className={`mt-1 text-2xl font-semibold ${tone}`}>{value}</p></Card>;
}
