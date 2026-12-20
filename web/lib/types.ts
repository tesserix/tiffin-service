export type Item = {
  id: string; name: string; description: string; kind: "item" | "thali";
  price_cents: number; photo_key: string; active: boolean;
};
export type MenuDay = { date: string; items: Item[]; open?: boolean };
export type User = {
  id: string; email: string; name: string; phone: string; owed_cents: number;
  is_admin: boolean; has_address: boolean;
};
export type Address = { line1: string; suburb: string; postcode: string; instructions: string; distance_km: number };
export type Line = { item_id: string; name: string; unit_price_cents: number; qty: number; reviewed: boolean };
export type OrderDay = {
  id: string; date: string; deliver_at: string; status: string; items_cents: number;
  delivery_fee_cents: number; total_cents: number; cancel_fee_cents: number; lines: Line[];
  can_modify: boolean; can_cancel: boolean; cancel_fee_now_cents: number;
};
export type Order = { id: string; payment_method: string; owed_applied_cents: number; created_at: string; days: OrderDay[] };
export type Quote = {
  days: { date: string; items_cents: number; delivery_fee_cents: number; total_cents: number }[];
  owed_cents: number; total_cents: number; distance_km: number;
};
export type PublicConfig = {
  timezone: string; delivery_time: string; today: string; currency: string; stripe_enabled: boolean;
  delivery_bands: { max_km: number; cents: number }[];
  cancellation_tiers: { lead_minutes: number; percent: number }[];
  free_lead_minutes: number; order_cutoff_minutes: number;
};
export type Card = {
  id: string; date: string; deliver_at: string; status: string; customer_name: string;
  phone_masked: string; area: string; has_notes: boolean; distance_km: number; payment_method: string;
  total_cents: number; collect_cents: number; cancel_fee_cents: number; lines: { name: string; qty: number }[] | null;
};
export type Overview = {
  from: string; to: string; orders: number; revenue_cents: number; customers: number; new_customers: number;
  returning_customers: number; cancelled_days: number; cancel_fee_cents: number; cancellation_rate: number;
  avg_rating: number; per_day: { date: string; orders: number; revenue_cents: number }[];
  top_items: { name: string; orders: number; customers: number; reorders: number; qty: number; reviews: number; avg_rating: number }[];
};
export type CustomerRow = {
  id: string; email_masked: string; name: string; phone_masked: string; orders: number; cancelled: number;
  spent_cents: number; owed_cents: number; last_order: string | null; joined_at: string;
};
export type ReviewRow = { customer_name: string; item_name: string; rating: number; comment: string; created_at: string };
export type Settings = {
  timezone: string; delivery_time: string; kitchen: { Lat: number; Lng: number };
  order_cutoff_minutes: number; modify_lead_minutes: number; free_lead_minutes: number;
  cancellation_tiers: { lead_minutes: number; percent: number }[];
  delivery_bands: { max_km: number; cents: number }[];
};
export type DayContact = { name: string; phone: string; address: string; instructions: string };
export type CustomerContact = { name: string; email: string; phone: string; address: string };
