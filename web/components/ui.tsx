"use client";
import { useRef, type ButtonHTMLAttributes, type ReactNode } from "react";
import { cn as cx } from "@/lib/utils";
import { Dialog, DialogContent, DialogTitle } from "./shadcn/dialog";
import { dishImage } from "@/lib/dishes";
import { LoaderCircle } from "lucide-react";

type BtnProps = ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "ghost" | "danger" | "soft"; size?: "sm" | "md" };
export function Button({ variant = "primary", size = "md", className, ...p }: BtnProps) {
  const styles = {
    primary: "bg-brand text-white shadow-xs hover:bg-brand-dark",
    soft: "bg-brand-soft text-brand-dark hover:bg-line",
    ghost: "border border-line bg-paper text-ink hover:bg-cream",
    danger: "bg-chili text-white hover:bg-[#b82000]",
  }[variant];
  return (
    <button
      {...p}
      className={cx(
        "inline-flex items-center justify-center gap-2 rounded-xl font-semibold transition active:scale-[.98] disabled:cursor-not-allowed disabled:opacity-50",
        size === "sm" ? "min-h-9 rounded-lg px-3 py-1.5 text-sm" : "min-h-11 px-4 py-2 text-sm",
        styles,
        className,
      )}
    />
  );
}

export const Card = ({ children, className }: { children: ReactNode; className?: string }) => (
  <div data-slot="card" className={cx("min-w-0 rounded-2xl border border-line bg-paper p-4 shadow-panel", className)}>{children}</div>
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
  "min-h-11 w-full rounded-xl border border-line bg-white px-3.5 py-2.5 text-base text-ink shadow-xs placeholder:text-muted focus:border-brand focus:ring-2 focus:ring-brand/15 sm:text-[15px]";

export function Chip({ children, tone = "neutral" }: { children: ReactNode; tone?: "neutral" | "good" | "warn" | "bad" | "brand" }) {
  const t = {
    neutral: "bg-cream text-muted border-line",
    good: "bg-leaf-soft text-leaf border-[#bfe9d2]",
    warn: "bg-amber-50 text-amber-900 border-amber-200",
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
  const opener = useRef<HTMLElement | null>(null);
  return (
    <Dialog open={open} onOpenChange={(next) => { if (!next) onClose(); }}>
      <DialogContent
        onOpenAutoFocus={() => {
          opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          opener.current?.focus();
        }}
      >
        <DialogTitle className="mb-4 pr-10 text-xl font-semibold">{title}</DialogTitle>
        {children}
      </DialogContent>
    </Dialog>
  );
}

export const ErrorNote = ({ message }: { message: string | null }) =>
  message ? <p role="alert" className="rounded-md border border-[#f6c7c3] bg-[#fdeceb] px-3.5 py-2.5 text-sm text-chili">{message}</p> : null;

export const Loading = ({ label = "Loading" }: { label?: string }) => (
  <p role="status" className="flex items-center justify-center gap-2 py-16 text-muted"><LoaderCircle size={18} className="animate-spin" aria-hidden />{label}…</p>
);

export function Photo({ itemKey, name, className }: { itemKey: string; name: string; kind?: string; className?: string }) {
  if (itemKey) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={dishImage(itemKey, name)} alt={name} loading="lazy" className={cx("object-cover", className, name.endsWith(" Thali") && "object-contain bg-[#39261e]")} />;
  }
  return (
    <div aria-hidden className={cx("flex items-center justify-center bg-cream text-line", className)}>
      <svg viewBox="0 0 48 48" className="h-10 w-10" fill="currentColor"><path d="M18 13c0-3 2-5 6-5s6 2 6 5" stroke="currentColor" strokeWidth="2.6" fill="none" strokeLinecap="round" /><rect x="12" y="13" width="24" height="7" rx="3.5" /><rect x="12" y="22" width="24" height="7" rx="3.5" /><rect x="12" y="31" width="24" height="7" rx="3.5" /></svg>
    </div>
  );
}

export const VegDot = ({ kind }: { kind: string }) => <span className="sr-only">{kind}</span>;

export function Stepper({ qty, onChange, label }: { qty: number; onChange: (n: number) => void; label: string }) {
  return (
    <div className="inline-flex items-center rounded-xl bg-brand-soft text-brand" role="group" aria-label={label}>
      <button type="button" aria-label={`Fewer ${label}`} onClick={() => onChange(qty - 1)} disabled={qty === 0} className="h-9 w-9 rounded-md text-lg font-semibold hover:bg-line disabled:text-muted/40">−</button>
      <span className="w-6 text-center text-[15px] font-semibold tabular-nums" aria-live="polite">{qty}</span>
      <button type="button" aria-label={`More ${label}`} onClick={() => onChange(qty + 1)} className="h-9 w-9 rounded-md text-lg font-semibold hover:bg-line">+</button>
    </div>
  );
}
