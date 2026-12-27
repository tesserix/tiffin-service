"use client";
import { useState } from "react";
import { api, ApiError } from "@/lib/api";
import { sizeName } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import { Button, Card, ErrorNote, Loading, inputCls } from "@/components/ui";

type Serving = { size: string; pieces: number; amount: number | null; revision: number };
type Profile = { profile: string; piece_unit: string; measure: string; dishes: string[]; sizes: Serving[] };

function Editor({ profile, reload }: { profile: Profile; reload: () => void }) {
  const [changes, setChanges] = useState<Serving[] | null>(null);
  const draft = changes ?? profile.sizes;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState(false);
  const [saved, setSaved] = useState(false);
  const dirty = draft.some((row, i) => row.pieces !== profile.sizes[i].pieces || row.amount !== profile.sizes[i].amount);
  const title = profile.profile.split("_").map(sizeName).join(" ");

  function edit(i: number, field: "pieces" | "amount", value: string) {
    setChanges(draft.map((row, index) => index === i ? { ...row, [field]: Number(value) } : row));
    setSaved(false);
    setError("");
  }

  async function save() {
    if (!dirty || busy || conflict) return;
    setBusy(true);
    setError("");
    try {
      await api("/admin/portions/" + encodeURIComponent(profile.profile), { method: "PUT", body: { sizes: draft } });
      setChanges(null);
      setSaved(true);
      reload();
    } catch (e) {
      setConflict(e instanceof ApiError && e.status === 409);
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return <Card>
    <form aria-label={title} className="space-y-4" onSubmit={e => { e.preventDefault(); void save(); }}>
      <div>
        <h2 className="text-lg font-semibold">{title}</h2>
        <p className="text-sm text-muted">{profile.dishes.join(" · ") || "No active dishes linked yet."}</p>
      </div>
      <fieldset disabled={busy || conflict} className="space-y-3">
        <div className="grid grid-cols-3 gap-2 text-sm font-medium text-muted">
          <span>Size</span><span>{profile.measure ? "Pieces" : "Eggs"}</span>
          {profile.measure && <span>Amount ({profile.measure})</span>}
        </div>
        {draft.map((row, i) => {
          const label = sizeName(row.size);
          return <div key={row.size} className="grid grid-cols-3 items-center gap-2">
            <span className="text-sm font-medium">{label}</span>
            <input className={inputCls} type="number" inputMode="numeric" required min={1} step={1}
              aria-label={label + (profile.measure ? " pieces" : " eggs")} value={row.pieces || ""}
              onChange={e => edit(i, "pieces", e.target.value)} />
            {row.amount !== null && <input className={inputCls} type="number" inputMode="numeric" required min={1} step={1}
              aria-label={label + " amount (" + profile.measure + ")"} value={row.amount || ""}
              onChange={e => edit(i, "amount", e.target.value)} />}
          </div>;
        })}
      </fieldset>
      <ErrorNote message={error} />
      {saved && <p role="status" className="text-sm font-medium text-brand">Portions saved.</p>}
      <div className="flex flex-wrap gap-2">
        {conflict ? <Button type="button" onClick={() => { setChanges(null); setError(""); setConflict(false); reload(); }}>Reload latest values</Button> : <>
          <Button disabled={!dirty || busy || saved}>{busy ? "Saving…" : "Save portions"}</Button>
          {dirty && !saved && <Button type="button" variant="ghost" disabled={busy} onClick={() => {
            setChanges(null); setError("");
          }}>Reset</Button>}
        </>}
      </div>
    </form>
  </Card>;
}

export default function Portions() {
  const { data, error, reload } = useLoad(() => api<{ profiles: Profile[] }>("/admin/portions"), "portions");
  return <div className="space-y-5">
    <div>
      <h1 className="text-2xl font-semibold">Portion sizes</h1>
      <p className="mt-1 max-w-3xl text-sm text-muted">Piece counts apply to every linked dish and thali. Weights and volumes apply to standalone dishes. Saving updates the customer menu and new orders. Prices and past orders stay the same.</p>
    </div>
    <ErrorNote message={error} />
    {error && <Button onClick={reload}>Retry</Button>}
    {!data && !error && <Loading />}
    <div className="grid items-start gap-4 xl:grid-cols-2">
      {data?.profiles.map(p => <Editor key={p.profile} profile={p} reload={reload} />)}
    </div>
  </div>;
}
