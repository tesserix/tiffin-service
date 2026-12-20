export const money = (cents: number) =>
  new Intl.NumberFormat("en-AU", { style: "currency", currency: "AUD" }).format(cents / 100);

const parse = (d: string) => new Date(`${d}T00:00:00`);

export const dayLabel = (d: string) => parse(d).toLocaleDateString("en-AU", { weekday: "short", day: "numeric", month: "short" });
export const dayParts = (d: string) => {
  const t = parse(d);
  return {
    dow: t.toLocaleDateString("en-AU", { weekday: "short" }),
    dom: t.getDate(),
    mon: t.toLocaleDateString("en-AU", { month: "short" }),
    weekend: t.getDay() === 0 || t.getDay() === 6,
  };
};
export const longDay = (d: string) => parse(d).toLocaleDateString("en-AU", { weekday: "long", day: "numeric", month: "long" });

export const addDays = (d: string, n: number) => {
  const t = parse(d);
  t.setDate(t.getDate() + n);
  const p = (x: number) => String(x).padStart(2, "0");
  return `${t.getFullYear()}-${p(t.getMonth() + 1)}-${p(t.getDate())}`;
};

export const statusLabel: Record<string, string> = {
  placed: "Placed", accepted: "Accepted", preparing: "Preparing", ready: "Ready",
  out_for_delivery: "On the way", delivered: "Delivered", cancelled: "Cancelled",
};

export const hoursLabel = (minutes: number) =>
  minutes % 60 === 0 ? `${minutes / 60} hr${minutes === 60 ? "" : "s"}` : minutes < 60 ? `${minutes} min` : `${(minutes / 60).toFixed(1)} hrs`;

export function policyText(c: { free_lead_minutes: number; cancellation_tiers: { lead_minutes: number; percent: number }[] }) {
  const bounds = [c.free_lead_minutes, ...c.cancellation_tiers.map((t) => t.lead_minutes)];
  const steps = c.cancellation_tiers.map((t, i) => `${t.percent}% within ${hoursLabel(bounds[i])}`);
  const last = bounds[bounds.length - 1];
  return `Change or cancel free more than ${hoursLabel(c.free_lead_minutes)} before delivery. After that you can only cancel, for a fee: ${steps.join(", ")}. Nothing can be changed or cancelled in the last ${hoursLabel(last)}.`;
}
