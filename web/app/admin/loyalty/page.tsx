"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { pointsLabel } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Member, Reward } from "@/lib/types";
import { Button, Card, Chip, ErrorNote, Field, Loading, inputCls } from "@/components/ui";

const blank = { name: "", description: "", points_cost: "", active: true };

function Rewards() {
  const { data, error, reload } = useLoad(() => api<{ rewards: Reward[] }>("/admin/rewards"), "rewards");
  const [form, setForm] = useState(blank);
  const [err, setErr] = useState<string | null>(null);
  const call = async (fn: () => Promise<unknown>) => {
    setErr(null);
    try {
      await fn();
      reload();
    } catch (e) {
      setErr((e as Error).message);
    }
  };
  const add = () => call(async () => {
    await api("/admin/rewards", { body: { ...form, points_cost: Number(form.points_cost) } });
    setForm(blank);
  });
  return (
    <Card>
      <h2 className="text-sm font-semibold">Rewards customers can redeem</h2>
      <ErrorNote message={err ?? error} />
      {!data ? <Loading /> : (
        <table className="mt-2 w-full text-left text-sm">
          <thead className="text-xs uppercase tracking-wide text-muted"><tr><th className="py-1 font-medium">Reward</th><th className="py-1 font-medium">Points</th><th className="py-1 font-medium">Status</th><th /></tr></thead>
          <tbody>{data.rewards.map((r) => (
            <tr key={r.id} className="border-t border-line">
              <td className="py-2">{r.name}{r.description && <span className="block text-muted">{r.description}</span>}</td>
              <td className="py-2 tabular-nums">{r.points_cost}</td>
              <td className="py-2">{r.active ? <Chip tone="good">Active</Chip> : <Chip>Hidden</Chip>}</td>
              <td className="py-2 text-right"><Button size="sm" variant="ghost" onClick={() => call(() => api(`/admin/rewards/${r.id}`, { method: "PUT", body: { name: r.name, description: r.description, points_cost: r.points_cost, photo_key: r.photo_key, active: !r.active } }))}>{r.active ? "Hide" : "Show"}</Button></td>
            </tr>
          ))}</tbody>
        </table>
      )}
      <div className="mt-4 grid gap-3 border-t border-line pt-4 sm:grid-cols-[1fr_1fr_8rem_auto] sm:items-end">
        <Field label="Name"><input className={inputCls} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></Field>
        <Field label="Description"><input className={inputCls} value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} /></Field>
        <Field label="Points"><input className={inputCls} inputMode="numeric" value={form.points_cost} onChange={(e) => setForm({ ...form, points_cost: e.target.value.replace(/\D/g, "") })} /></Field>
        <Button disabled={!form.name || !form.points_cost} onClick={add}>Add reward</Button>
      </div>
    </Card>
  );
}

function Lookup() {
  const [id, setId] = useState("");
  const [member, setMember] = useState<Member | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [delta, setDelta] = useState("");
  const [note, setNote] = useState("");
  const find = async (value = id) => {
    setErr(null);
    try {
      setMember(await api<Member>(`/admin/loyalty/${encodeURIComponent(value.trim().toUpperCase())}`));
    } catch (e) {
      setMember(null);
      setErr((e as Error).message);
    }
  };
  const adjust = async () => {
    if (!member) return;
    setErr(null);
    try {
      await api(`/admin/loyalty/${member.user_id}/adjust`, { body: { delta: Number(delta), note } });
      setDelta("");
      setNote("");
      await find(member.loyalty_id);
    } catch (e) {
      setErr((e as Error).message);
    }
  };
  return (
    <Card>
      <h2 className="text-sm font-semibold">Look up a member</h2>
      <div className="mt-2 flex gap-2">
        <input className={`${inputCls} max-w-56 font-mono uppercase`} placeholder="MD-XXXX-XXXX" aria-label="Member ID" value={id} onChange={(e) => setId(e.target.value)} onKeyDown={(e) => e.key === "Enter" && find()} />
        <Button disabled={!id} onClick={() => find()}>Find</Button>
      </div>
      <div className="mt-3"><ErrorNote message={err} /></div>
      {member && (
        <div className="mt-3 space-y-3 text-sm">
          <p><span className="font-semibold">{member.name || "Member"}</span> · {member.tier} · <span className="tabular-nums">{pointsLabel(member.balance)}</span> <span className="text-muted">({pointsLabel(member.lifetime)} earned in total)</span></p>
          <p>Referrals · {member.pending_referrals} pending · {member.completed_referrals} rewarded · {pointsLabel(member.referral_points)} earned</p>
          <div className="grid gap-2 sm:grid-cols-[8rem_1fr_auto]">
            <input className={inputCls} inputMode="numeric" placeholder="+100 or -50" aria-label="Points to add or remove" value={delta} onChange={(e) => setDelta(e.target.value.replace(/[^\d-]/g, ""))} />
            <input className={inputCls} placeholder="Reason (required)" aria-label="Reason" maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} />
            <Button disabled={!delta || delta === "-" || !note.trim()} onClick={adjust}>Adjust</Button>
          </div>
          <table className="w-full"><tbody>{member.recent.map((e, i) => (
            <tr key={i} className="border-t border-line">
              <td className="py-1.5 text-muted">{new Date(e.at).toLocaleDateString("en-AU")}</td>
              <td className="py-1.5">{e.reason}{e.note && ` · ${e.note}`}
                {e.referral_id && <small className="block break-all text-muted">Ref {e.referral_id}</small>}
              </td>
              <td className="py-1.5 text-right tabular-nums">{e.delta > 0 ? "+" : ""}{e.delta}</td>
            </tr>
          ))}</tbody></table>
        </div>
      )}
    </Card>
  );
}

export default function Loyalty() {
  return (
    <div className="space-y-5">
      <div><h1 className="text-xl font-semibold">Rewards &amp; points</h1><p className="text-sm text-muted">Points are credited when an order is delivered, on food spend only. Earn rate and tiers are in Settings.</p></div>
      <Rewards />
      <Lookup />
    </div>
  );
}
