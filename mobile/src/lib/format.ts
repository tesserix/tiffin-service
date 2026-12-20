export const money = (cents: number) => `$${(cents / 100).toFixed(2)}`;

const parse = (d: string) => new Date(`${d}T00:00:00`);
export const longDay = (d: string) => parse(d).toLocaleDateString("en-AU", { weekday: "long", day: "numeric", month: "long" });
export const shortDay = (d: string) => {
  const t = parse(d);
  return `${t.toLocaleDateString("en-AU", { weekday: "short" })} ${t.getDate()}`;
};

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

export const hoursLabel = (m: number) => (m % 60 === 0 ? `${m / 60} hr${m === 60 ? "" : "s"}` : m < 60 ? `${m} min` : `${(m / 60).toFixed(1)} hrs`);

export function policyText(c: { free_lead_minutes: number; cancellation_tiers: { lead_minutes: number; percent: number }[] }) {
  const bounds = [c.free_lead_minutes, ...c.cancellation_tiers.map((t) => t.lead_minutes)];
  const steps = c.cancellation_tiers.map((t, i) => `${t.percent}% within ${hoursLabel(bounds[i])}`);
  return `Change or cancel free more than ${hoursLabel(c.free_lead_minutes)} before delivery. After that you can only cancel, for a fee: ${steps.join(", ")}. Nothing can be changed or cancelled in the last ${hoursLabel(bounds[bounds.length - 1])}.`;
}

export const clock12 = (hhmm: string) => {
  const [h, m] = hhmm.split(":").map(Number);
  return `${h % 12 === 0 ? 12 : h % 12}:${String(m).padStart(2, "0")} ${h < 12 ? "am" : "pm"}`;
};
