"use client";
import { useDecision } from "@/components/Decision";
import { useState } from "react";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { useSession } from "@/components/session";
import { Button, Card, Chip, ErrorNote, Field, inputCls, Loading } from "@/components/ui";

type Member = { email: string; owner: boolean; chef: boolean; driver: boolean };
const blank: Member = { email: "", owner: false, chef: false, driver: false };
const roles = [
  ["owner", "Owner", "All areas, including team access, finances, cooking and delivery."],
  ["chef", "Chef", "Update portions, accept orders, claim dishes and see an assigned order’s address."],
  ["driver", "Delivery", "Pick up ready orders, view assigned delivery details and confirm receipt."],
] as const;

export default function Team() {
  const decide = useDecision();
  const { user } = useSession();
  const team = useLoad(() => api<{ members: Member[] }>("/admin/team"), "team");
  const [form, setForm] = useState(blank);
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const access = form.owner || form.chef || form.driver;
  async function save() {
    const email = form.email.trim().toLowerCase();
    if (!editing && team.data?.members.some(m => m.email === email)) {
      setError("This account already has access. Choose Edit next to their email.");
      return;
    }
    if (!await decide({ title: "Team access", message: (access ? "Save these permissions for " : "Remove all access for ") + email + "?", action: access ? "Save access" : "Remove access", danger: !access })) return;
    setError("");
    setNotice("");
    setBusy(true);
    try {
      await api("/admin/team", { method: "PUT", body: { ...form, email } });
      setNotice(access ? "Access saved. The team member can sign in with Google." : "Access removed.");
      setForm(blank);
      setEditing(false);
      team.reload();
    } catch (e) { setError((e as Error).message); }
    finally { setBusy(false); }
  }

  return <div className="space-y-5">
    <div><h1 className="text-2xl font-semibold">Team access</h1>
      <p className="mt-1 text-sm text-muted">Use each person’s Google email. Owners can already cook and deliver. A team member can hold more than one role.</p>
    </div>
    <ErrorNote message={error || team.error} />
    {notice && <p role="status" className="text-sm font-semibold text-brand">{notice}</p>}
    <div className="grid items-start gap-4 xl:grid-cols-2">
      <Card>
        <h2 className="mb-3 font-semibold">{editing ? "Edit permissions" : "Add a team member"}</h2>
        <form onSubmit={e => { e.preventDefault(); void save(); }} className="space-y-4">
          <Field label="Google email"><input required type="email" autoComplete="off" maxLength={254} disabled={editing || busy} value={form.email} onChange={e => setForm({ ...form, email: e.target.value })} className={inputCls} /></Field>
          {roles.map(([key, title, details]) => <label key={key} className="flex cursor-pointer items-start gap-3">
            <input type="checkbox" className="mt-1 size-4 accent-emerald-800" disabled={busy} checked={form[key]} onChange={e => setForm({ ...form, [key]: e.target.checked })} />
            <span><strong>{title}</strong><span className="block text-sm text-muted">{details}</span></span>
          </label>)}
          <div className="flex flex-wrap gap-2">
            <Button disabled={busy || !team.data || (!editing && !access)} variant={editing && !access ? "danger" : "primary"}>{editing && !access ? "Remove access" : "Save permissions"}</Button>
            {editing && <Button type="button" variant="ghost" disabled={busy} onClick={() => { setForm(blank); setEditing(false); }}>Cancel</Button>}
          </div>
        </form>
      </Card>
      <Card><h2 className="mb-2 font-semibold">Current team</h2>
        {!team.data && !team.error && <Loading />}
        {team.data?.members.map(m => <div key={m.email} className="flex flex-wrap items-center justify-between gap-2 border-t border-line py-3">
          <div><p className="mb-1 break-all text-sm font-semibold">{m.email}</p>
            <div className="flex flex-wrap gap-1">{roles.map(([key, title]) => m[key] && <Chip key={key} tone="brand">{title}</Chip>)}</div>
          </div>
          {user?.email.toLowerCase() === m.email ? <Chip>You</Chip> :
            <Button size="sm" variant="ghost" disabled={busy} onClick={() => { setEditing(true); setForm(m); setNotice(""); setError(""); window.scrollTo(0, 0); }}>Edit</Button>}
        </div>)}
      </Card>
    </div>
  </div>;
}
