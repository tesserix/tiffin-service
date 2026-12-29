export type Shares = Record<string, number>;
export type SplitDraft = { people: string[]; mode: "equal" | "amount"; amounts: Record<string, string> };
export type Balance = { id: string; paid: number; share: number; settled: number; balance: number };
export type Transfer = { from: string; to: string; cents: number };
export type Settlement = { id: string; sender: string; recipient: string; cents: number; created_at: string };

export function centsOf(value: string) {
  if (!/^\d+(\.\d{1,2})?$/.test(value)) return 0;
  const cents = Math.round(Number(value) * 100);
  return Number.isSafeInteger(cents) ? cents : 0;
}

export function allocate(total: number, people: string[], mode: SplitDraft["mode"], amounts: Record<string, string>): Shares | null {
  if (!people.length || total < people.length || new Set(people).size !== people.length) return null;
  const parts = people.map((id, index) => mode === "equal"
    ? Math.floor(total / people.length) + Number(index < total % people.length)
    : centsOf(amounts[id] ?? ""));
  if (parts.some(n => n <= 0) || parts.reduce((sum, n) => sum + n, 0) !== total) return null;
  return Object.fromEntries(people.map((id, i) => [id, parts[i]]));
}

export function repayments(balances: Pick<Balance, "id" | "balance">[]): Transfer[] {
  const ranked = (sign: number) => balances.filter(p => p.balance * sign > 0)
    .map(p => ({ id: p.id, left: Math.abs(p.balance) }))
    .sort((a, b) => b.left - a.left || a.id.localeCompare(b.id));
  const debtors = ranked(-1);
  const creditors = ranked(1);
  const transfers: Transfer[] = [];
  let i = 0, j = 0;
  while (i < debtors.length && j < creditors.length) {
    const from = debtors[i], to = creditors[j];
    const cents = Math.min(from.left, to.left);
    transfers.push({ from: from.id, to: to.id, cents });
    from.left -= cents;
    to.left -= cents;
    if (!from.left) i++;
    if (!to.left) j++;
  }
  return transfers;
}
