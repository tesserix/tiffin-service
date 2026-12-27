"use client";
import { useDecision } from "@/components/Decision";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { Button, Card, Chip, ErrorNote, Loading, Stars, inputCls } from "./ui";

type Review = {
  id: string; alias: string; dish: string; month: string; rating: number; chef_rating: number | null;
  comment: string; replies: { author: string; message: string }[];
};
type Page = { total: number; food: number | null; chef: number | null; reviews: Review[] };

function Reply({ id, owner, refresh }: { id: string; owner: boolean; refresh: () => void }) {
  const decide = useDecision();
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function act(action: "reply" | "hide") {
    if (action === "hide" && !await decide({ title: "Hide review?", message: "This review and its replies will disappear from the public page.", action: "Hide review", danger: true })) return;
    setBusy(true);
    setError("");
    try {
      await api("/admin/reviews/" + id + "/" + action, { body: action === "reply" ? { message } : {} });
      setMessage("");
      refresh();
    } catch (e) { setError((e as Error).message); }
    finally { setBusy(false); }
  }
  return <div className="mt-4 space-y-2 border-t border-line pt-3">
    <label className="block text-sm font-medium">Reply as Mother’s Den Kitchen
      <textarea className={inputCls + " mt-2"} maxLength={1000} value={message} onChange={e => setMessage(e.target.value)} placeholder="Leave out names and private order details." />
    </label>
    <ErrorNote message={error} />
    <div className="flex flex-wrap gap-2">
      <Button size="sm" disabled={busy || !message.trim()} onClick={() => act("reply")}>Post public reply</Button>
      {owner && <Button size="sm" variant="ghost" disabled={busy} onClick={() => act("hide")}>Hide review</Button>}
    </div>
  </div>;
}

export function ReviewFeed({ staff = false, owner = false }: { staff?: boolean; owner?: boolean }) {
  const [offset, setOffset] = useState(0);
  const { data, error, reload } = useLoad(() => api<Page>("/reviews?offset=" + offset), String(offset));
  useEffect(() => {
    const timer = setInterval(() => { if (!document.hidden) reload(); }, 30000);
    window.addEventListener("focus", reload);
    return () => { clearInterval(timer); window.removeEventListener("focus", reload); };
  }, [reload]);
  if (!data) return error ? <ErrorNote message={error} /> : <Loading />;
  return <section className="space-y-4" aria-label="Public reviews">
    <ErrorNote message={error} />
    <div className="grid grid-cols-3 divide-x divide-brand/15 rounded-2xl bg-brand-soft py-5 text-center tabular-nums">
      {[["Reviews", data.total], ["Food", data.food ? data.food.toFixed(1) + " / 5" : "—"], ["Chef", data.chef ? data.chef.toFixed(1) + " / 5" : "—"]].map(([name, value]) =>
        <div key={name}><p className="text-sm text-muted">{name}</p><strong className="text-lg">{value}</strong></div>)}
    </div>
    {!data.total && <Card>No public reviews yet. After delivery, you can share your experience from My orders.</Card>}
    <div className="grid items-start gap-4 md:grid-cols-2">
      {data.reviews.map(r => <Card key={r.id}>
        <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="font-semibold">{r.dish}</h2><Chip tone="good">Verified order</Chip></div>
        <p className="mt-1 text-xs text-muted">{r.alias} · {new Date(r.month + "T00:00:00").toLocaleDateString("en-AU", { month: "long", year: "numeric" })}</p>
        <div className="mt-3 flex flex-wrap gap-4 text-sm">
          <span className="flex items-center gap-2">Food <Stars value={r.rating} /></span>
          {r.chef_rating && <span className="flex items-center gap-2">Chef <Stars value={r.chef_rating} /></span>}
        </div>
        {r.comment && <p className="mt-3 whitespace-pre-wrap break-words">{r.comment}</p>}
        {r.replies.map((reply, i) => <div key={i} className="mt-3 rounded-xl bg-leaf-soft p-3 text-sm">
          <strong>{reply.author}</strong><p className="mt-1 whitespace-pre-wrap break-words">{reply.message}</p>
        </div>)}
        {staff && <Reply id={r.id} owner={owner} refresh={reload} />}
      </Card>)}
    </div>
    {data.total > 20 || offset > 0 ? <div className="flex justify-between">
      <Button disabled={!offset} variant="ghost" onClick={() => setOffset(offset - 20)}>Previous</Button>
      <Button disabled={offset + 20 >= data.total} variant="ghost" onClick={() => setOffset(offset + 20)}>Next</Button>
    </div> : null}
  </section>;
}
