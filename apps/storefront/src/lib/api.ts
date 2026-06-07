// Typed fetch client. All server state flows through TanStack Query, which calls
// these functions. Access token is read from the auth store; a 401 triggers one
// refresh-and-retry before surfacing the error.
import type { Product, Order, TokenPair } from "@atlas/types";
import { useAuth } from "../store/auth";
import { supabase } from "./supabase";
import { demoProduct, demoProducts } from "./demoCatalog";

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
  if (res.status === 401 && retry) {
    if (useAuth.getState().source === "supabase" && supabase) {
      const { data } = await supabase.auth.refreshSession();
      if (data.session) {
        useAuth.getState().setExternalToken(data.session.access_token, data.session.user.email);
        return request<T>(path, init, false);
      }
    } else if (useAuth.getState().refreshToken) {
      const ok = await useAuth.getState().refresh();
      if (ok) return request<T>(path, init, false);
    }
  }
  if (!res.ok) {
    const body = await res.json().catch(() => ({ code: "error", message: res.statusText }));
    throw new ApiError(res.status, body.code, body.message);
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

export interface CheckoutSession {
  id: string;
  status: string;
  lines: { sku_id: string; unit_price: number; qty: number; line_total: number }[];
  subtotal: { amount: number; currency: string };
  discount: { amount: number; currency: string };
  total: { amount: number; currency: string };
  expires_at: string;
}

export interface PaymentCheckout {
  provider: "stripe" | "mock";
  url?: string;
  order_id?: string;
}

export const api = {
  // auth
  login: (email: string, password: string) =>
    request<TokenPair>("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) }),
  register: (email: string, password: string, full_name: string) =>
    request<TokenPair>("/auth/register", { method: "POST", body: JSON.stringify({ email, password, full_name }) }),
  refresh: (refresh_token: string) =>
    request<TokenPair>("/auth/refresh", { method: "POST", body: JSON.stringify({ refresh_token }) }, false),

  // catalog
  products: async (params: { q?: string; category?: string; page?: number } = {}) => {
    const qs = new URLSearchParams(
      Object.entries(params).filter(([, v]) => v != null).map(([k, v]) => [k, String(v)]),
    );
    try {
      return await request<{ items: Product[]; page: { total: number; page: number; per_page: number } }>(
        `/storefront/products?${qs}`,
      );
    } catch (error) {
      if (isCatalogFallbackError(error)) return demoProducts(params);
      throw error;
    }
  },
  product: async (slug: string) => {
    try {
      return await request<Product>(`/storefront/products/${slug}`);
    } catch (error) {
      if (isCatalogFallbackError(error)) return demoProduct(slug);
      throw error;
    }
  },

  // checkout
  startCheckout: (items: { sku_id: string; qty: number }[], coupon_code?: string) =>
    request<CheckoutSession>("/storefront/checkout", { method: "POST", body: JSON.stringify({ items, coupon_code }) }),
  checkout: (id: string) => request<CheckoutSession>(`/storefront/checkout/${id}`),
  beginPayment: (checkout_session_id: string) =>
    request<PaymentCheckout>("/storefront/payments/checkout", {
      method: "POST",
      body: JSON.stringify({ checkout_session_id }),
    }),

  // orders
  orders: (page = 1) =>
    request<{ items: { id: string; number: string; status: string; total: { amount: number; currency: string }; placed_at: string }[]; page: { total: number; page: number; per_page: number } }>(
      `/storefront/orders?page=${page}`,
    ),
  order: (id: string) => request<Order>(`/storefront/orders/${id}`),

  // returns
  requestReturn: (order_id: string, reason: string, lines: { order_line_id: string; qty: number; restock: boolean }[]) =>
    request<unknown>("/storefront/returns", { method: "POST", body: JSON.stringify({ order_id, reason, lines }) }),
};

function isCatalogFallbackError(error: unknown) {
  return error instanceof TypeError || (error instanceof ApiError && error.status >= 500);
}
