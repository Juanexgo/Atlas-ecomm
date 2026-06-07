// Hand-authored domain DTOs shared by both apps.
// In CI these are REGENERATED from docs/openapi.yaml via `pnpm types:gen`
// (openapi-typescript -> src/api.ts). The aliases below give ergonomic names.

export type UUID = string;

export interface Money {
  amount: number;
  currency: string;
}

export type OrderStatus =
  | "created" | "processing" | "packed" | "shipped"
  | "delivered" | "returned" | "cancelled";

export interface Sku {
  id: UUID;
  code: string;
  price: Money;
  compare_at?: Money | null;
  available: number;
}

export interface Variant {
  id: UUID;
  title: string;
  attributes: Record<string, string>;
  skus: Sku[];
}

export interface Product {
  id: UUID;
  title: string;
  slug: string;
  description: string;
  brand?: string | null;
  category?: string | null;
  images: string[];
  variants: Variant[];
  rating?: number | null;
}

export interface OrderEvent {
  from_status?: OrderStatus | null;
  to_status: OrderStatus;
  note?: string | null;
  created_at: string;
}

export interface Order {
  id: UUID;
  number: string;
  status: OrderStatus;
  total: Money;
  lines: { id: UUID; sku: string; title: string; qty: number; unit_price: Money }[];
  timeline: OrderEvent[];
  placed_at: string;
}

export interface FraudScore {
  order_id: UUID;
  score: number;
  level: "low" | "medium" | "high";
  signals: { code: string; weight: number; detail: string }[];
}

export interface AnalyticsOverview {
  revenue: Money;
  orders: number;
  aov: Money;
  return_rate: number;
  customer_growth: number;
}

export interface TokenPair {
  access_token: string;
  refresh_token: string;
  expires_in: number;
}
