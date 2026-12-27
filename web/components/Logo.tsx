export function LogoMark({ size = 32 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 48 48" aria-hidden="true">
      <rect width="48" height="48" rx="10" fill="#1f4d3a" />
      <path d="M18 13c0-3 2-5 6-5s6 2 6 5" stroke="#fff" strokeWidth="2.6" fill="none" strokeLinecap="round" />
      <rect x="12" y="13" width="24" height="7" rx="3" fill="#fff" />
      <rect x="12" y="22" width="24" height="7" rx="3" fill="#fff" />
      <rect x="12" y="31" width="24" height="7" rx="3" fill="#fff" />
    </svg>
  );
}

export function Logo({ sub = true }: { sub?: boolean }) {
  return (
    <span className="inline-flex items-center gap-2" aria-label="Mother's Den Tiffin Service">
      <LogoMark />
      <span className="leading-none">
        <span className="block font-display text-[19px] font-bold tracking-tight text-ink">Mother&apos;s Den</span>
        {sub && <span className="mt-0.5 block text-[10px] font-medium uppercase tracking-[0.16em] text-muted">Tiffin Service</span>}
      </span>
    </span>
  );
}
