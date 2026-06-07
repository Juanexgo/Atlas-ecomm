import { useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Badge, Button, Card, EmptyState, Input, Skeleton } from "@atlas/ui";
import { formatMoney } from "@atlas/utils";
import type { Product, Sku } from "@atlas/types";
import { api, ApiError, type CreateProductInput } from "../lib/api";

interface FormState {
  title: string;
  slug: string;
  description: string;
  brand: string;
  category: string;
  image: string;
  variant: string;
  sku: string;
  amount: string;
  currency: string;
  compareAt: string;
  initialStock: string;
  reorderPoint: string;
}

const EMPTY_FORM: FormState = {
  title: "", slug: "", description: "", brand: "", category: "", image: "",
  variant: "Default", sku: "", amount: "", currency: "MXN", compareAt: "",
  initialStock: "10", reorderPoint: "5",
};

function slugify(value: string) {
  return value.toLowerCase().trim().replace(/[^a-z0-9]+/g, "-").replace(/(^-|-$)/g, "");
}

export function ProductsPage() {
  const qc = useQueryClient();
  const [form, setForm] = useState<FormState>(EMPTY_FORM);
  const [editing, setEditing] = useState<Product | null>(null);
  const [editForm, setEditForm] = useState<FormState>(EMPTY_FORM);
  const [feedback, setFeedback] = useState<string | null>(null);
  const query = useQuery({ queryKey: ["products"], queryFn: () => api.products() });
  const create = useMutation({
    mutationFn: (body: CreateProductInput) => api.createProduct(body),
    onSuccess: () => {
      setForm(EMPTY_FORM);
      setFeedback("Product published with its initial inventory.");
      qc.invalidateQueries({ queryKey: ["products"] });
      qc.invalidateQueries({ queryKey: ["inventory"] });
      qc.invalidateQueries({ queryKey: ["analytics"] });
    },
  });
  const archive = useMutation({
    mutationFn: (id: string) => api.archiveProduct(id),
    onSuccess: () => {
      setFeedback("Product archived and removed from the storefront.");
      qc.invalidateQueries({ queryKey: ["products"] });
    },
  });
  const update = useMutation({
    mutationFn: () => api.updateProduct(editing!.id, {
      title: editForm.title.trim(), slug: slugify(editForm.slug), description: editForm.description.trim(),
      brand: editForm.brand.trim() || undefined, category: editForm.category.trim() || undefined,
      image: editForm.image.trim() || undefined, sku_id: editing?.variants[0]?.skus[0]?.id,
      amount: Number(editForm.amount), currency: editForm.currency.trim().toUpperCase(),
      compare_at: editForm.compareAt.trim() ? Number(editForm.compareAt) : null,
      clear_compare_at: !editForm.compareAt.trim(),
    }),
    onSuccess: () => {
      setEditing(null);
      setEditForm(EMPTY_FORM);
      setFeedback("Product details updated.");
      qc.invalidateQueries({ queryKey: ["products"] });
    },
    onError: (err) => {
      setFeedback(err instanceof ApiError ? err.message : "Unable to update product.");
    },
  });

  function patch(key: keyof FormState, value: string) {
    setForm((current) => ({
      ...current,
      [key]: value,
      ...(key === "title" && (!current.slug || current.slug === slugify(current.title))
        ? { slug: slugify(value) }
        : {}),
    }));
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    setFeedback(null);
    const amount = Number(form.amount);
    const compareAt = Number(form.compareAt);
    const initialStock = Number(form.initialStock);
    const reorderPoint = Number(form.reorderPoint);
    const currency = form.currency.trim().toUpperCase();
    if (!form.title.trim() || !form.slug.trim() || !form.sku.trim()) {
      setFeedback("Title, slug and SKU are required.");
      return;
    }
    if (!Number.isInteger(amount) || amount <= 0 || !Number.isInteger(initialStock) || initialStock < 0) {
      setFeedback("Price and stock must be valid whole numbers in minor units.");
      return;
    }
    if (!/^[A-Z]{3}$/.test(currency)) {
      setFeedback("Currency must be a 3-letter ISO code, like MXN or USD.");
      return;
    }
    if (form.compareAt.trim() && (!Number.isInteger(compareAt) || compareAt <= amount)) {
      setFeedback("Compare-at price must be a whole number greater than the sale price.");
      return;
    }
    create.mutate({
      title: form.title.trim(), slug: slugify(form.slug), description: form.description.trim(),
      brand: form.brand.trim() || undefined, category: form.category.trim() || undefined,
      images: form.image.trim() ? [form.image.trim()] : [],
      variants: [{
        title: form.variant.trim() || "Default", attributes: {},
        skus: [{
          code: form.sku.trim().toUpperCase(), amount, currency,
          compare_at: form.compareAt.trim() ? compareAt : undefined,
          initial_stock: initialStock, reorder_point: Math.max(0, Math.round(reorderPoint || 0)),
          warehouse_code: "DC-1",
        }],
      }],
    });
  }

  function startEdit(product: Product) {
    const sku = product.variants[0]?.skus[0];
    setEditing(product);
    setFeedback(null);
    setEditForm({
      ...EMPTY_FORM,
      title: product.title, slug: product.slug, description: product.description,
      brand: product.brand ?? "", category: product.category ?? "", image: product.images[0] ?? "",
      amount: sku ? String(sku.price.amount) : "",
      currency: sku?.price.currency ?? "MXN",
      compareAt: sku?.compare_at ? String(sku.compare_at.amount) : "",
    });
  }

  function patchEdit(key: keyof FormState, value: string) {
    setEditForm((current) => ({ ...current, [key]: value }));
  }

  const products = query.data?.items ?? [];
  const error =
    create.error instanceof ApiError
      ? create.error.message
      : create.isError
        ? "Unable to publish product."
        : update.error instanceof ApiError
          ? update.error.message
          : update.isError
            ? "Unable to update product."
            : null;
  const editAmount = Number(editForm.amount);
  const editCompareAt = Number(editForm.compareAt);
  const editReady =
    !!editForm.title.trim() &&
    !!editForm.slug.trim() &&
    Number.isInteger(editAmount) &&
    editAmount > 0 &&
    /^[A-Z]{3}$/.test(editForm.currency.trim().toUpperCase()) &&
    (!editForm.compareAt.trim() || (Number.isInteger(editCompareAt) && editCompareAt > editAmount));

  return (
    <div className="space-y-6">
      <header>
        <h1 className="text-2xl font-semibold tracking-tight">Products</h1>
        <p className="text-sm text-muted-foreground">Publish merchandise and seed its initial stock.</p>
      </header>
      <div className="grid gap-6 xl:grid-cols-[360px_1fr]">
        <Card>
          <h2 className="font-semibold">Add product</h2>
          <form className="mt-4 space-y-3" onSubmit={submit}>
            <Field label="Title"><Input value={form.title} onChange={(e) => patch("title", e.target.value)} placeholder="Canvas weekender" /></Field>
            <Field label="Slug"><Input value={form.slug} onChange={(e) => patch("slug", e.target.value)} placeholder="canvas-weekender" /></Field>
            <Field label="Description"><Input value={form.description} onChange={(e) => patch("description", e.target.value)} placeholder="Short product story" /></Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Brand"><Input value={form.brand} onChange={(e) => patch("brand", e.target.value)} placeholder="atlas" /></Field>
              <Field label="Category"><Input value={form.category} onChange={(e) => patch("category", e.target.value)} placeholder="apparel" /></Field>
            </div>
            <Field label="Image URL"><Input value={form.image} onChange={(e) => patch("image", e.target.value)} placeholder="https://..." /></Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Variant"><Input value={form.variant} onChange={(e) => patch("variant", e.target.value)} /></Field>
              <Field label="SKU"><Input value={form.sku} onChange={(e) => patch("sku", e.target.value)} placeholder="BAG-001" /></Field>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Price (minor units)"><Input type="number" min={1} value={form.amount} onChange={(e) => patch("amount", e.target.value)} placeholder="129900" /></Field>
              <Field label="Currency"><Input value={form.currency} maxLength={3} onChange={(e) => patch("currency", e.target.value.toUpperCase())} placeholder="MXN" /></Field>
            </div>
            <Field label="Compare-at price (optional)"><Input type="number" min={1} value={form.compareAt} onChange={(e) => patch("compareAt", e.target.value)} placeholder="159900" /></Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Initial stock"><Input type="number" min={0} value={form.initialStock} onChange={(e) => patch("initialStock", e.target.value)} /></Field>
              <Field label="Low-stock alert"><Input type="number" min={0} value={form.reorderPoint} onChange={(e) => patch("reorderPoint", e.target.value)} /></Field>
            </div>
            {(feedback || error) && <p className={error ? "text-sm text-destructive" : "text-sm text-success"}>{error ?? feedback}</p>}
            <Button className="w-full" loading={create.isPending}>Publish product</Button>
          </form>
        </Card>
        <div className="space-y-6">
          {editing && (
            <Card className="space-y-4 border-primary/40">
              <div><h2 className="font-semibold">Edit {editing.title}</h2><p className="text-sm text-muted-foreground">Update the storefront story and primary SKU price.</p></div>
              <div className="grid gap-3 md:grid-cols-2">
                <Field label="Title"><Input value={editForm.title} onChange={(e) => patchEdit("title", e.target.value)} /></Field>
                <Field label="Slug"><Input value={editForm.slug} onChange={(e) => patchEdit("slug", e.target.value)} /></Field>
                <Field label="Brand"><Input value={editForm.brand} onChange={(e) => patchEdit("brand", e.target.value)} /></Field>
                <Field label="Category"><Input value={editForm.category} onChange={(e) => patchEdit("category", e.target.value)} /></Field>
                <Field label="Primary image URL"><Input value={editForm.image} onChange={(e) => patchEdit("image", e.target.value)} /></Field>
                <div className="grid grid-cols-2 gap-3">
                  <Field label="Price (minor units)"><Input type="number" min={1} value={editForm.amount} onChange={(e) => patchEdit("amount", e.target.value)} /></Field>
                  <Field label="Currency"><Input value={editForm.currency} maxLength={3} onChange={(e) => patchEdit("currency", e.target.value.toUpperCase())} /></Field>
                </div>
                <Field label="Compare-at price"><Input type="number" min={1} value={editForm.compareAt} onChange={(e) => patchEdit("compareAt", e.target.value)} placeholder="Leave empty to remove sale" /></Field>
              </div>
              <Field label="Description"><Input value={editForm.description} onChange={(e) => patchEdit("description", e.target.value)} /></Field>
              <div className="flex gap-3"><Button onClick={() => update.mutate()} loading={update.isPending} disabled={!editReady}>Save changes</Button><Button variant="ghost" onClick={() => setEditing(null)}>Cancel</Button></div>
            </Card>
          )}
          <Card>
            <h2 className="mb-4 font-semibold">Live catalog</h2>
            {query.isLoading ? <Skeleton className="h-48 w-full" /> : products.length === 0 ? (
              <EmptyState title="No products yet" hint="Publish the first item from the form." />
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead><tr className="border-b border-border text-left text-xs text-muted-foreground"><th className="pb-2">Product</th><th className="pb-2">Category</th><th className="pb-2">SKU</th><th className="pb-2 text-right">Price</th><th className="pb-2 text-right">Available</th><th className="pb-2 text-right">Action</th></tr></thead>
                  <tbody>{products.map((product) => {
                    const sku = product.variants[0]?.skus[0];
                    return <tr key={product.id} className="border-b border-border last:border-0">
                      <td className="py-3 pr-3 font-medium">{product.title}</td>
                      <td className="py-3 pr-3 text-muted-foreground">{product.category ?? "Uncategorized"}</td>
                      <td className="py-3 pr-3 font-mono text-xs">{sku?.code ?? "—"}</td>
                      <td className="py-3 text-right">{sku ? <PriceCell sku={sku} /> : "—"}</td>
                      <td className="py-3 text-right"><Badge tone={(sku?.available ?? 0) > 5 ? "success" : "warning"}>{sku?.available ?? 0}</Badge></td>
                      <td className="py-3 text-right"><div className="flex justify-end gap-2"><Button size="sm" variant="secondary" onClick={() => startEdit(product)}>Edit</Button><Button size="sm" variant="ghost" onClick={() => archive.mutate(product.id)} loading={archive.isPending && archive.variables === product.id}>Archive</Button></div></td>
                    </tr>;
                  })}</tbody>
                </table>
              </div>
            )}
          </Card>
        </div>
      </div>
    </div>
  );
}

function PriceCell({ sku }: { sku: Sku }) {
  const onSale = sku.compare_at && sku.compare_at.amount > sku.price.amount;
  return (
    <div className="flex flex-col items-end gap-1">
      <span>{formatMoney(sku.price)}</span>
      {onSale && (
        <span className="text-xs text-muted-foreground line-through">
          {formatMoney(sku.compare_at!)}
        </span>
      )}
    </div>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return <label className="block space-y-1"><span className="text-xs font-medium text-muted-foreground">{label}</span>{children}</label>;
}
