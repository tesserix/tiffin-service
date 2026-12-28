export type Item = {
  portion?: string;
  id: string; name: string; description: string; kind: "item" | "thali";
  price_cents: number; photo_key: string; photos: string[]; sizes: ItemSize[]; active: boolean;
};
export type MenuDay = {
  date: string; items: Item[]; open: boolean; reason?: "paused" | "closed_day" | "cutoff" | "sold_out";
  cutoff_at: string; left?: number; note?: string; delivery_start: string; delivery_end: string;
};
export type User = {
  picture?: string;
  id: string; email: string; name: string; phone: string; owed_cents: number;
  is_admin: boolean; is_chef: boolean; is_driver?: boolean; has_address: boolean;
};
export type Address = { needs_check?: boolean; line1: string; suburb: string; postcode: string; instructions: string; distance_km: number };
export type Line = { item_id: string; name: string; unit_price_cents: number; qty: number; reviewed: boolean };
export type RewardLine = { reward_id: string; name: string; points_cost: number; qty: number };
export type OrderDay = {
  address?: string;
  collect_cents: number; payment_reference: string;
  id: string; date: string; deliver_at: string; deliver_until: string; status: string; items_cents: number;
  delivery_fee_cents: number; total_cents: number; cancel_fee_cents: number; cancelled_by?: string; cancel_reason?: string; has_payid_proof?: boolean; lines: Line[];
  rewards: RewardLine[]; points_spent: number;
  can_modify: boolean; can_cancel: boolean; cancel_fee_now_cents: number;
};
export type Order = { payid?: string; payid_name?: string; dietary: string; id: string; payment_method: string; owed_applied_cents: number; created_at: string; days: OrderDay[] };
export type Quote = {
  days: { date: string; items_cents: number; delivery_fee_cents: number; total_cents: number }[];
  owed_cents: number; total_cents: number; distance_km: number;
  points_spend: number; points_balance: number; points_earn: number;
};
export type DayRule = { open: boolean; delivery_start: string; delivery_end: string; cutoff_days_before: number; cutoff_time: string };
export type LoyaltyTier = { name: string; min_lifetime: number; multiplier_pct: number };
export type LoyaltyConfig = { enabled: boolean; points_per_dollar: number; point_value_cents: number; tiers: LoyaltyTier[] };
type OrderingRules = {
  allow_kitchen_notes?: boolean;
  delivery_radius: { threshold_km: number; minimum_cents: number; party_km: number };
};
export type PublicConfig = OrderingRules & {
  payid_enabled: boolean;
  timezone: string; today: string; currency: string; stripe_enabled: boolean; paused: boolean;
  schedule: DayRule[]; loyalty: LoyaltyConfig;
  delivery_bands: { max_km: number; cents: number }[];
  cancellation_tiers: { lead_minutes: number; percent: number }[];
  free_lead_minutes: number;
};
export type Reward = { id: string; name: string; description: string; points_cost: number; photo_key: string; active: boolean };
export type LedgerEntry = { delta: number; reason: string; note: string; at: string; referral_id?: string };
export type LoyaltySummary = {
  referral_bonuses: number[]; pending_referrals: number; completed_referrals: number; referral_points: number; welcome_pending: boolean;
  user_id: string; loyalty_id: string; balance: number; lifetime: number; tier: string; next_tier: string;
  points_to_next: number; point_value_cents: number; recent: LedgerEntry[];
};
export type KitchenEvent = { line: string; actor: string; chef: string; action: string; at: string };
export type Card = { order_id: string; history: KitchenEvent[] | null; payment_reference: string; dietary?: string;
  id: string; date: string; deliver_at: string; status: string; customer_name: string;
  phone_masked: string; area: string; has_notes: boolean; distance_km: number; payment_method: string;
  total_cents: number; collect_cents: number; cancel_fee_cents: number; cancelled_by?: string; cancel_reason?: string; has_payid_proof?: boolean; lines: { id: string; name: string; qty: number }[] | null;
};
export type Stop = Card & { seq: number; located: boolean; leg_km: number; cum_km: number; eta_at: string; late: boolean };
export type DeliveryRun = {
  date: string; window_start: string; window_end: string; stops: Stop[]; done: Stop[];
  total_km: number; collected_cents: number; remaining_cash_cents: number;
};
export type AvailabilityDay = {
  date: string; booked: number; max_meals?: number; closed: boolean; note: string;
  open: boolean; reason?: string; cutoff_at: string; left?: number;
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
export type ReviewRow = { chef_rating: number; customer_name: string; item_name: string; rating: number; comment: string; created_at: string };
export type Settings = OrderingRules & {
  hide_order_count?: boolean;
  payid: string; payid_name: string;
  timezone: string; schedule: DayRule[]; max_meals_per_day: number; pause_orders: boolean;
  kitchen: { Lat: number; Lng: number }; modify_lead_minutes: number; free_lead_minutes: number;
  cancellation_tiers: { lead_minutes: number; percent: number }[];
  delivery_bands: { max_km: number; cents: number }[];
  loyalty: LoyaltyConfig;
};
export type Member = LoyaltySummary & { name: string };
export type DayContact = { name: string; phone: string; address: string; instructions: string };
export type CustomerContact = { name: string; email: string; phone: string; address: string };
export type Finance = {
  payid_to_collect_cents: number;
  from: string; to: string; delivered_days: number; food_cents: number; delivery_fee_cents: number; sales_cents: number;
  cash_to_collect_cents: number; cancel_fees_cents: number; fees_owed_cents: number;
  points_issued: number; points_redeemed: number; points_refunded: number; points_adjusted: number;
  points_outstanding: number; points_liability_cents: number;
  per_day: { date: string; delivered: number; sales_cents: number }[];
};
export type ItemSize = { portion?: string; size: "small" | "medium" | "large"; price_cents: number; components: { item_id: string; name: string; qty: number }[] };
