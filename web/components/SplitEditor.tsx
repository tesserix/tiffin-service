"use client";
import { money } from "@/lib/format";
import { allocate, centsOf, type SplitDraft } from "@/lib/splits";
import { Select, type Option } from "./Select";
import { Button, inputCls } from "./ui";

type Props = {
  total: number;
  options: Option[];
  draft: SplitDraft;
  onChange: (next: SplitDraft) => void;
};

export function SplitEditor({ total, options, draft, onChange }: Props) {
  const { people, mode, amounts } = draft;
  const shares = allocate(total, people, mode, amounts);
  const remaining = total - people.reduce((sum, id) => sum + centsOf(amounts[id] ?? ""), 0);
  const available = options.filter(p => !people.includes(p.value));
  return <div className="space-y-3 rounded-xl border border-line p-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h3 className="text-sm font-semibold">Split between</h3>
      <div className="flex gap-1">
        {(["equal", "amount"] as const).map(value =>
          <Button key={value} type="button" size="sm" aria-pressed={mode === value} variant={mode === value ? "soft" : "ghost"}
            onClick={() => onChange({ ...draft, mode: value })}>{value === "equal" ? "Equally" : "By amount"}</Button>)}
      </div>
    </div>
    {available.length > 0 && <Select label="Add person" value="" options={available} placeholder="Add a person…"
      onChange={id => onChange({ ...draft, people: [...people, id] })} />}
    {people.map(id => {
      const name = options.find(p => p.value === id)?.label ?? "Participant";
      return <div key={id} className="flex items-center gap-2 text-sm">
        <span className="min-w-0 flex-1 break-words">{name}</span>
        {mode === "equal" ? <strong>{shares ? money(shares[id]) : "—"}</strong> :
          <input className={inputCls + " max-w-24"} aria-label={name + " share (AUD)"} placeholder="0.00"
            inputMode="decimal" value={amounts[id] ?? ""} onChange={e => onChange({ ...draft, amounts: { ...amounts, [id]: e.target.value } })} />}
        <button type="button" aria-label={"Remove " + name} className="size-10 rounded-lg text-lg text-muted hover:bg-cream"
          onClick={() => onChange({ ...draft, people: people.filter(p => p !== id) })}>×</button>
      </div>;
    })}
    <p role="status" className="text-xs text-muted">
      {!people.length ? "Choose at least one person." : !total ? "Enter the total paid to preview shares." :
        shares ? money(total) + " allocated" : mode === "equal" ? "Allow at least one cent per person." :
          remaining ? money(Math.abs(remaining)) + (remaining > 0 ? " left to assign" : " over the total") : "Enter a positive share for each person."}
    </p>
  </div>;
}
