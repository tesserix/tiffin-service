"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Item } from "@/lib/types";
import { Button, Card, Chip, ErrorNote, Field, Loading, Modal, Photo, inputCls } from "@/components/ui";

type Draft = { id?: string; name: string; description: string; kind: "item" | "thali"; price: string; active: boolean };
const blank: Draft = { name: "", description: "", kind: "item", price: "", active: true };

export default function Items() {
  const { data, error, reload } = useLoad(() => api<{ items: Item[] }>("/admin/items"), "items");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [uploadError, setUploadError] = useState<string | null>(null);

  const save = async () => {
    if (!draft) return;
    setFormError(null);
    const price = Math.round(parseFloat(draft.price) * 100);
    if (Number.isNaN(price) || price < 0) return setFormError("Enter a price like 14.50");
    const body = { name: draft.name, description: draft.description, kind: draft.kind, price_cents: price, active: draft.active };
    try {
      if (draft.id) await api(`/admin/items/${draft.id}`, { method: "PUT", body });
      else await api("/admin/items", { body });
      setDraft(null);
      reload();
    } catch (e) {
      setFormError((e as Error).message);
    }
  };

  const upload = async (id: string, file: File) => {
    setBusy(id);
    const form = new FormData();
    form.append("file", file);
    try {
      await api(`/admin/items/${id}/photo`, { form });
      reload();
    } catch (e) {
      setUploadError((e as Error).message);
    } finally {
      setBusy(null);
    }
  };

  if (!data) return <Loading />;
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div><h1 className="text-3xl font-semibold">Items &amp; thalis</h1><p className="mt-1 text-muted">Price and photo changes show on the customer site straight away. Orders already placed keep their price.</p></div>
        <Button onClick={() => { setFormError(null); setDraft(blank); }}>Add item</Button>
      </div>
      <ErrorNote message={error ?? uploadError} />
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {data.items.map((i) => (
          <Card key={i.id} className={`flex flex-col overflow-hidden p-0 ${i.active ? "" : "opacity-60"}`}>
            <Photo itemKey={i.photo_key} name={i.name} kind={i.kind} className="h-40 w-full" />
            <div className="flex flex-1 flex-col p-4">
              <div className="flex items-start justify-between gap-2"><h2 className="text-lg font-semibold">{i.name}</h2><span className="font-extrabold tracking-tight text-lg">{money(i.price_cents)}</span></div>
              <p className="mt-1 line-clamp-2 flex-1 text-sm text-muted">{i.description || "No description"}</p>
              <div className="mt-3 flex flex-wrap items-center gap-2">
                {i.kind === "thali" && <Chip tone="brand">Thali</Chip>}{!i.active && <Chip tone="bad">Hidden</Chip>}
                <span className="ml-auto flex gap-2">
                  <label className="cursor-pointer rounded-full border border-line bg-paper px-3.5 py-1.5 text-sm hover:bg-cream focus-within:outline-2">
                    {busy === i.id ? "Uploading…" : i.photo_key ? "Replace photo" : "Add photo"}
                    <input type="file" accept="image/jpeg,image/png,image/webp" className="sr-only" onChange={(e) => { const f = e.target.files?.[0]; if (f) void upload(i.id, f); e.target.value = ""; }} />
                  </label>
                  <Button size="sm" variant="soft" onClick={() => { setFormError(null); setDraft({ id: i.id, name: i.name, description: i.description, kind: i.kind, price: (i.price_cents / 100).toFixed(2), active: i.active }); }}>Edit</Button>
                </span>
              </div>
            </div>
          </Card>
        ))}
      </div>
      <Modal open={!!draft} onClose={() => setDraft(null)} title={draft?.id ? "Edit item" : "New item"}>
        {draft && (
          <div className="space-y-3">
            <Field label="Name"><input className={inputCls} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} /></Field>
            <Field label="Description"><textarea className={inputCls} rows={2} value={draft.description} onChange={(e) => setDraft({ ...draft, description: e.target.value })} /></Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Type"><select className={inputCls} value={draft.kind} onChange={(e) => setDraft({ ...draft, kind: e.target.value as "item" | "thali" })}><option value="item">Single item</option><option value="thali">Thali</option></select></Field>
              <Field label="Price (AUD)"><input className={inputCls} inputMode="decimal" placeholder="14.50" value={draft.price} onChange={(e) => setDraft({ ...draft, price: e.target.value })} /></Field>
            </div>
            <label className="flex items-center gap-2"><input type="checkbox" className="h-4 w-4 accent-[#ff3008]" checked={draft.active} onChange={(e) => setDraft({ ...draft, active: e.target.checked })} /> Available to customers</label>
            <ErrorNote message={formError} />
            <div className="flex justify-end gap-2"><Button variant="ghost" onClick={() => setDraft(null)}>Cancel</Button><Button onClick={save}>Save</Button></div>
          </div>
        )}
      </Modal>
    </div>
  );
}
