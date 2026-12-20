"use client";
import { useEffect, type ButtonHTMLAttributes, type ReactNode } from "react";

const cx = (...c: (string | false | undefined)[]) => c.filter(Boolean).join(" ");

type BtnProps = ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "ghost" | "danger" | "soft"; size?: "sm" | "md" };
export function Button({ variant = "primary", size = "md", className, ...p }: BtnProps) {
  const styles = {
    primary: "bg-brand text-white hover:bg-brand-dark",
    soft: "bg-cream text-ink hover:bg-line",
    ghost: "border border-line bg-paper text-ink hover:bg-cream",
    danger: "bg-chili text-white hover:bg-[#b82000]",
  }[variant];
  return (
    <button
      {...p}
      className={cx(
        "inline-flex items-center justify-center gap-2 rounded-full font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-50",
        size === "sm" ? "px-3.5 py-1.5 text-sm" : "px-5 py-2.5 text-[15px]",
        styles,
        className,
      )}
    />
  );
}

export const Card = ({ children, className }: { children: ReactNode; className?: string }) => (
  <div className={cx("rounded-2xl border border-line bg-paper p-5", className)}>{children}</div>
);

export function Field({ label, children, hint }: { label: string; children: ReactNode; hint?: string }) {
  return (
    <label className="block">
      <span className="mb-1 block text-sm font-medium text-ink">{label}</span>
      {children}
      {hint && <span className="mt-1 block text-xs text-muted">{hint}</span>}
    </label>
  );
}

export const inputCls =
  "w-full rounded-xl border border-line bg-cream px-3.5 py-3 text-[15px] text-ink placeholder:text-muted/70 focus:border-ink focus:bg-white focus:outline-none";

export function Chip({ children, tone = "neutral" }: { children: ReactNode; tone?: "neutral" | "good" | "warn" | "bad" | "brand" }) {
  const t = {
    neutral: "bg-cream text-muted border-line",
    good: "bg-leaf-soft text-leaf border-[#bfe9d2]",
    warn: "bg-brand-soft text-brand-dark border-[#ffd2c9]",
    bad: "bg-[#fdeceb] text-chili border-[#f6c7c3]",
    brand: "bg-ink text-cream border-ink",
  }[tone];
  return <span className={cx("inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-medium", t)}>{children}</span>;
}

export const statusTone = (s: string) =>
  s === "delivered" ? "good" : s === "cancelled" ? "bad" : s === "placed" ? "neutral" : "warn";

export function Stars({ value, onChange }: { value: number; onChange?: (n: number) => void }) {
  return (
    <span className="inline-flex" role={onChange ? "radiogroup" : "img"} aria-label={`${value} out of 5`}>
      {[1, 2, 3, 4, 5].map((n) => (
        <button
          key={n}
          type="button"
          disabled={!onChange}
          onClick={() => onChange?.(n)}
          aria-label={`${n} star${n > 1 ? "s" : ""}`}
          className={cx("text-xl leading-none", n <= Math.round(value) ? "text-[#f5a623]" : "text-line", onChange ? "cursor-pointer" : "cursor-default")}
        >
          ★
        </button>
      ))}
    </span>
  );
}

export function Modal({ open, onClose, title, children }: { open: boolean; onClose: () => void; title: string; children: ReactNode }) {
  useEffect(() => {
    if (!open) return;
    const h = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", h);
    return () => window.removeEventListener("keydown", h);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-ink/40 p-0 sm:items-center sm:p-4" onClick={onClose}>
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(e) => e.stopPropagation()}
        className="max-h-[90vh] w-full overflow-y-auto rounded-t-3xl bg-paper p-6 shadow-xl sm:max-w-lg sm:rounded-3xl"
      >
        <h2 className="mb-3 text-xl font-semibold">{title}</h2>
        {children}
      </div>
    </div>
  );
}

export const ErrorNote = ({ message }: { message: string | null }) =>
  message ? <p role="alert" className="rounded-xl border border-[#f6c7c3] bg-[#fdeceb] px-3.5 py-2.5 text-sm text-chili">{message}</p> : null;

export const Loading = ({ label = "Loading" }: { label?: string }) => (
  <p role="status" className="py-16 text-center text-muted">{label}…</p>
);

const emojiFor = (name: string, kind: string) => {
  const n = name.toLowerCase();
  const rules: [string, string][] = [["gulab", "🍮"], ["roti", "🫓"], ["chole", "🫘"], ["rajma", "🫘"], ["chicken", "🍗"], ["paneer", "🧀"], ["dal", "🥣"], ["rice", "🍚"], ["biryani", "🍛"]];
  return rules.find(([k]) => n.includes(k))?.[1] ?? (kind === "thali" ? "🍛" : "🍽️");
};
const tiles = ["from-[#ffe2b8] to-[#ffb86b]", "from-[#ffd6cf] to-[#ff9d8a]", "from-[#d9f2c2] to-[#9ed67a]", "from-[#fff0a8] to-[#ffd154]"];

export function Photo({ itemKey, name, kind, className }: { itemKey: string; name: string; kind: string; className?: string }) {
  if (itemKey) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={`/media/${itemKey}`} alt={name} loading="lazy" className={cx("object-cover", className)} />;
  }
  const tone = tiles[(name.length + kind.length) % tiles.length];
  return (
    <div aria-hidden className={cx("flex items-center justify-center bg-gradient-to-br text-[5rem] leading-none", tone, className)}>
      <span className="drop-shadow-sm">{emojiFor(name, kind)}</span>
    </div>
  );
}

export const VegDot = ({ kind }: { kind: string }) => <span className="sr-only">{kind}</span>;

export function Stepper({ qty, onChange, label }: { qty: number; onChange: (n: number) => void; label: string }) {
  return (
    <div className="inline-flex items-center rounded-full bg-cream" role="group" aria-label={label}>
      <button type="button" aria-label={`Fewer ${label}`} onClick={() => onChange(qty - 1)} disabled={qty === 0} className="h-9 w-9 rounded-full text-lg font-semibold hover:bg-line disabled:text-muted/40">−</button>
      <span className="w-6 text-center text-[15px] font-bold tabular-nums" aria-live="polite">{qty}</span>
      <button type="button" aria-label={`More ${label}`} onClick={() => onChange(qty + 1)} className="h-9 w-9 rounded-full text-lg font-semibold hover:bg-line">+</button>
    </div>
  );
}
