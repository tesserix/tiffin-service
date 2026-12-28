import Image from "next/image";

export function LogoMark({ size = 48 }: { size?: number }) {
  return (
    <Image unoptimized src="/brand/mothers-den.webp" alt="" width={size} height={size}
      className="shrink-0 rounded-full" />
  );
}

export function Logo({ sub = true }: { sub?: boolean }) {
  return (
    <span className="inline-flex items-center gap-1.5 sm:gap-2" aria-label="Mother's Den Tiffin Service">
      <LogoMark />
      <span className="leading-none">
        <span className="block font-display text-base font-bold tracking-tight text-brand-dark sm:text-xl">Mother&apos;s Den</span>
        {sub && <span className="mt-1 block text-[9px] font-semibold uppercase tracking-widest text-chili sm:text-[10px]">Tiffin Service</span>}
      </span>
    </span>
  );
}
