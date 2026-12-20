"use client";
import { useEffect, type ButtonHTMLAttributes, type ReactNode } from "react";

const cx = (...c: (string | false | undefined)[]) => c.filter(Boolean).join(" ");

type BtnProps = ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "ghost" | "danger" | "soft"; size?: "sm" | "md" };
export function Button({ variant = "primary", size = "md", className, ...p }: BtnProps) {
  const styles = {
    primary: "bg-saffron text-white hover:bg-saffron-dark shadow-sm",
    soft: "bg-saffron-soft text-saffron-dark hover:bg-[#f6dcb8]",
    ghost: "border border-line bg-paper text-ink hover:bg-cream",
    danger: "bg-chili text-white hover:bg-[#9a2a18]",
  }[variant];
  return (
    <button
      {...p}
      className={cx(
        "inline-flex items-center justify-center gap-2 rounded-full font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50",
        size === "sm" ? "px-3.5 py-1.5 text-sm" : "px-5 py-2.5 text-[15px]",
        styles,
        className,
      )}
    />
  );
}

export const Card = ({ children, className }: { children: ReactNode; className?: string }) => (
  <div className={cx("rounded-2xl border border-line bg-paper p-5 shadow-[0_1px_0_rgba(43,33,24,0.03)]", className)}>{children}</div>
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
  "w-full rounded-xl border border-line bg-white px-3.5 py-2.5 text-[15px] text-ink placeholder:text-muted/70 focus:border-saffron focus:outline-none";

export function Chip({ children, tone = "neutral" }: { children: ReactNode; tone?: "neutral" | "good" | "warn" | "bad" | "brand" }) {
  const t = {
    neutral: "bg-cream text-muted border-line",
    good: "bg-leaf-soft text-leaf border-[#cfe3ca]",
    warn: "bg-saffron-soft text-saffron-dark border-[#f1d3a6]",
    bad: "bg-[#fbe4df] text-chili border-[#f1c5bc]",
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
          className={cx("text-xl leading-none", n <= Math.round(value) ? "text-saffron" : "text-line", onChange ? "cursor-pointer" : "cursor-default")}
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
  message ? <p role="alert" className="rounded-xl border border-[#f1c5bc] bg-[#fbe4df] px-3.5 py-2.5 text-sm text-chili">{message}</p> : null;

export const Loading = ({ label = "Loading" }: { label?: string }) => (
  <p role="status" className="py-16 text-center text-muted">{label}…</p>
);

export function Photo({ itemKey, name, kind, className }: { itemKey: string; name: string; kind: string; className?: string }) {
  if (itemKey) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={`/media/${itemKey}`} alt={name} loading="lazy" className={cx("object-cover", className)} />;
  }
  return (
    <div
      aria-hidden
      className={cx("flex items-center justify-center bg-gradient-to-br font-display text-3xl text-white/90", kind === "thali" ? "from-saffron to-chili" : "from-leaf to-[#a8b96a]", className)}
    >
      {name.slice(0, 1)}
    </div>
  );
}

export const VegDot = ({ kind }: { kind: string }) => <span className="sr-only">{kind}</span>;

export function Stepper({ qty, onChange, label }: { qty: number; onChange: (n: number) => void; label: string }) {
  return (
    <div className="inline-flex items-center rounded-full border border-line bg-white" role="group" aria-label={label}>
      <button type="button" aria-label={`Fewer ${label}`} onClick={() => onChange(qty - 1)} disabled={qty === 0} className="h-9 w-9 rounded-full text-lg text-saffron-dark hover:bg-saffron-soft disabled:text-line">−</button>
      <span className="w-7 text-center text-[15px] font-medium tabular-nums" aria-live="polite">{qty}</span>
      <button type="button" aria-label={`More ${label}`} onClick={() => onChange(qty + 1)} className="h-9 w-9 rounded-full text-lg text-saffron-dark hover:bg-saffron-soft">+</button>
    </div>
  );
}
