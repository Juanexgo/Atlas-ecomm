// Admin typed fetch client. All server state flows through TanStack Query.
// 401 → one refresh-and-retry. Bearer token from the admin auth store.
import type { Order, FraudScore, AnalyticsOverview, TokenPair, Product } from "@atlas/types";
import { useAuth } from "../store/auth";

const BASE = import.meta.env.VITE_API_BASE_URL ?? "/api/v1";

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
  }
}

async function request<T>(path: string, init: RequestInit = {}, retry = true): Promise<T> {
  const { accessToken } = useAuth.getState();
  const headers: Record<string, string> = { "Content-Type": "application/json", ...(init.headers as Record<string, string>) };
  if (accessToken) headers.Authorization = `Bearer ${accessToken}`;
  const res = await fetch(`${BASE}${path}`, { ...init, headers });
  if (res.status === 401 && retry && useAuth.getState().refreshToken) {
    if (await useAuth.getState().refresh()) return request<T>(path, init, false);
  }
  if (!res.ok) {
    const body = await res.json().catch(() => ({ code: "error", message: res.statusText }));
    throw new ApiError(res.status, body.code, body.message);
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

export interface OrderListItem {
  id: string;
  number: string;
  status: string;
  total: { amount: number; currency: string };
  placed_at: string;
}
export interface Coupon {
  id: string; code: string; kind: string; value: number;
  min_subtotal: number; active: boolean; expires_at: string | null;
}
export interface InventoryLevel {
  sku_id: string;
  sku: string;
  product_title: string;
  warehouse_id: string;
  warehouse: string;
  on_hand: number;
  held: number;
  available: number;
  reorder_point: number;
}
export interface CreateProductInput {
  title: string;
  slug: string;
  description: string;
  brand?: string;
  category?: string;
  images: string[];
  variants: {
    title: string;
    attributes: Record<string, string>;
    skus: {
      code: string;
      amount: number;
      currency: string;
      compare_at?: number;
      initial_stock: number;
      reorder_point: number;
      warehouse_code: string;
    }[];
  }[];
}
export interface UpdateProductInput {
  title: string; slug: string; description: string; brand?: string; category?: string;
  image?: string; sku_id?: string; amount?: number; currency?: string;
  compare_at?: number | null; clear_compare_at?: boolean;
}
export interface ReturnRequest {
  id: string; order_id: string; order_number: string; status: string; reason: string;
  refund_amount: number; currency: string; created_at: string;
}
export interface Warehouse { id: string; code: string; name: string }
export interface InventoryTransfer {
  id: string;
  from_warehouse: Warehouse;
  to_warehouse: Warehouse;
  status: "in_transit" | "received";
  lines: { id: string; sku_id: string; sku: string; qty: number }[];
  created_at: string;
  received_at?: string | null;
}
export interface ListResponse<T> { items: T[] | null }
export interface AuditEntry {
  id: string; action: string; entity_type: string; entity_id?: string | null;
  metadata: Record<string, unknown>; created_at: string; actor_email?: string | null;
}

export const api = {
  login: (email: string, password: string) =>
    request<TokenPair>("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) }),

  orders: (status?: string, page = 1) =>
    request<{ items: OrderListItem[]; page: { total: number; page: number; per_page: number } }>(
      `/admin/orders?status=${status ?? ""}&page=${page}`,
    ),
  order: (id: string) => request<Order>(`/admin/orders/${id}`),
  transitionOrder: (id: string, to: string, note?: string) =>
    request<Order>(`/admin/orders/${id}/transition`, { method: "POST", body: JSON.stringify({ to, note }) }),
  addOrderNote: (id: string, note: string) =>
    request<Order>(`/admin/orders/${id}/notes`, { method: "POST", body: JSON.stringify({ note }) }),

  products: () =>
    request<{ items: Product[]; page: { total: number; page: number; per_page: number } }>(
      "/storefront/products?page=1",
    ),
  createProduct: (body: CreateProductInput) =>
    request<{ id: string }>("/admin/products", { method: "POST", body: JSON.stringify(body) }),
  archiveProduct: (id: string) => request<void>(`/admin/products/${id}/archive`, { method: "POST" }),
  updateProduct: (id: string, body: UpdateProductInput) =>
    request<void>(`/admin/products/${id}`, { method: "PATCH", body: JSON.stringify(body) }),

  inventory: () => request<ListResponse<InventoryLevel>>("/admin/inventory"),
  adjustInventory: (skuID: string, warehouse_id: string, qty_delta: number) =>
    request<void>(`/admin/inventory/${skuID}/adjustments`, {
      method: "POST",
      body: JSON.stringify({ warehouse_id, qty_delta }),
    }),
  warehouses: () => request<ListResponse<Warehouse>>("/admin/inventory/warehouses"),
  transfers: () => request<ListResponse<InventoryTransfer>>("/admin/inventory/transfers"),
  createTransfer: (body: { from_warehouse_id: string; to_warehouse_id: string; sku_id: string; qty: number }) =>
    request<InventoryTransfer>("/admin/inventory/transfers", { method: "POST", body: JSON.stringify(body) }),
  receiveTransfer: (id: string) =>
    request<InventoryTransfer>(`/admin/inventory/transfers/${id}/receive`, { method: "POST" }),

  fraudScores: (level?: string) => request<FraudScore[]>(`/admin/fraud/scores?level=${level ?? ""}`),

  approveReturn: (id: string, refund_amount: number, currency = "USD") =>
    request<unknown>(`/admin/returns/${id}/approve`, { method: "POST", body: JSON.stringify({ refund_amount, currency }) }),
  rejectReturn: (id: string) => request<unknown>(`/admin/returns/${id}/reject`, { method: "POST" }),
  refundReturn: (id: string) => request<unknown>(`/admin/returns/${id}/refund`, { method: "POST" }),
  returns: (status?: string) =>
    request<{ items: ReturnRequest[]; page: { total: number; page: number; per_page: number } }>(
      `/admin/returns?status=${status ?? ""}`,
    ),

  coupons: () => request<Coupon[]>("/admin/coupons"),
  createCoupon: (body: { code: string; kind: string; value: number; currency?: string; min_subtotal?: number }) =>
    request<{ id: string; code: string }>("/admin/coupons", { method: "POST", body: JSON.stringify(body) }),
  deactivateCoupon: (id: string) => request<unknown>(`/admin/coupons/${id}/deactivate`, { method: "POST" }),

  analytics: () => request<AnalyticsOverview & {
    top_products: { title: string; units: number }[];
    low_inventory_products: { sku: string; available: number }[];
  }>("/admin/analytics/overview"),
  audit: () => request<{ items: AuditEntry[] }>("/admin/audit"),
};
