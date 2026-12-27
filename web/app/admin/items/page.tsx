"use client";
import { useRef, useState } from "react";
import { api, photoLimit, photoTooLarge } from "@/lib/api";
import { dishDescription } from "@/lib/dishes";
import { money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Item } from "@/lib/types";
import { Select } from "@/components/Select";
import { Gallery, PhotoManager } from "@/components/Gallery";
import { SizesEditor } from "@/components/SizesEditor";
import { Button, Card, Chip, ErrorNote, Field, Loading, Modal, Photo, inputCls } from "@/components/ui";

type Draft = { id?: string; name: string; description: string; kind: "item" | "thali"; price: string; active: boolean };
const blank: Draft = { name: "", description: "", kind: "item", price: "", active: true };

export default function Items() {
  const { data, error, reload } = useLoad(() => api<{ items: Item[] }>("/admin/items"), "items");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [gallery, setGallery] = useState<string | null>(null);
  const [files, setFiles] = useState<File[]>([]);
  const picker = useRef<HTMLInputElement>(null);

  const save = async () => {
    if (!draft) return;
    setFormError(null);
    const price = Math.round(parseFloat(draft.price) * 100);
    if (Number.isNaN(price) || price < 0) return setFormError("Enter a price like 14.50");
    const body = { name: draft.name, description: draft.description, kind: draft.kind, price_cents: price, active: draft.active };
    let createdId = "";
    try {
      if (draft.id) await api(`/admin/items/${draft.id}`, { method: "PUT", body });
      else {
        if (files.length === 0) return setFormError("Add at least 1 photo");
        if (files.some(photoTooLarge)) return setFormError(`Choose photos up to ${photoLimit} MB each.`);
        const created = await api<Item>("/admin/items", { body });
        createdId = created.id;
        for (const f of files) {
          const form = new FormData();
          form.append("file", f);
          await api(`/admin/items/${created.id}/photos`, { form });
        }
        if (draft.active) await api(`/admin/items/${created.id}`, { method: "PUT", body });
        setFiles([]);
      }
      setDraft(null);
      reload();
    } catch (e) {
      if (createdId) { setDraft(null); setGallery(createdId); reload(); }
      setFormError((e as Error).message);
    }
  };

  if (!data) return error ? <ErrorNote message={error} /> : <Loading />;
  const editing = draft?.id ? data.items.find((i) => i.id === draft.id) : undefined;
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div><h1 className="text-2xl font-semibold">Items &amp; thalis</h1><p className="mt-1 text-muted">Each item needs 1 to 5 photos before it can be available. Changes show on the customer site straight away. Orders already placed keep their price.</p></div>
        <Button onClick={() => { setFormError(null); setFiles([]); setDraft(blank); }}>Add item</Button>
      </div>
      <ErrorNote message={error} />
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {data.items.map((i) => (
          <Card key={i.id} className={`flex flex-col overflow-hidden p-0 ${i.active ? "" : "opacity-60"}`}>
            <Photo itemKey={i.photo_key} name={i.name} kind={i.kind} className="aspect-[3/2] w-full" />
            <div className="flex flex-1 flex-col p-4">
              <div className="flex items-start justify-between gap-2"><h2 className="text-lg font-semibold">{i.name}</h2><span className="font-semibold tracking-tight text-lg">{money(i.price_cents)}</span></div>
              <p className="mt-1 line-clamp-2 flex-1 text-sm text-muted">{dishDescription(i.description) || "No description"}</p>
              <div className="mt-3 flex flex-wrap items-center gap-2">
                {i.kind === "thali" && <Chip tone="brand">Thali</Chip>}{!i.active && <Chip tone="bad">Hidden</Chip>}
                <span className="ml-auto flex gap-2">
                  <Button size="sm" variant="soft" onClick={() => setGallery(i.id)}>{i.photos.length}/5 photos</Button>
                  <Button size="sm" variant="soft" onClick={() => { setFormError(null); setDraft({ id: i.id, name: i.name, description: dishDescription(i.description), kind: i.kind, price: (i.price_cents / 100).toFixed(2), active: i.active }); }}>Edit</Button>
                </span>
              </div>
            </div>
          </Card>
        ))}
      </div>
      <Gallery item={data.items.find((i) => i.id === gallery) ?? null} onClose={() => setGallery(null)} onChanged={reload} />
      <Modal open={!!draft} onClose={() => setDraft(null)} title={draft?.id ? "Edit item" : "New item"}>
        {draft && (
          <div className="space-y-3">
            <Field label="Name"><input className={inputCls} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} /></Field>
            <Field label="Description"><textarea className={inputCls} rows={2} value={draft.description} onChange={(e) => setDraft({ ...draft, description: e.target.value })} /></Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Type"><Select label="Type" value={draft.kind} onChange={(v) => setDraft({ ...draft, kind: v as "item" | "thali" })} options={[{ value: "item", label: "Single item" }, { value: "thali", label: "Thali" }]} /></Field>
              <Field label="Price (AUD)"><input className={inputCls} inputMode="decimal" placeholder="14.50" value={draft.price} onChange={(e) => setDraft({ ...draft, price: e.target.value })} /></Field>
            </div>
            <label className="flex items-center gap-2"><input type="checkbox" className="h-4 w-4 accent-[#1f4d3a]" checked={draft.active} onChange={(e) => setDraft({ ...draft, active: e.target.checked })} /> Available to customers</label>
            {editing && (
              <>
                <hr className="border-line" />
                <PhotoManager item={editing} onChanged={reload} />
                {editing.kind === "thali" && (
                  <>
                    <hr className="border-line" />
                    <SizesEditor key={editing.id} item={editing} singles={data.items.filter((i) => i.kind === "item")} onChanged={reload} />
                  </>
                )}
              </>
            )}
            {!draft.id && (
              <div>
                <span className="text-sm font-medium">Photos ({files.length}/5, at least 1)</span>
                <div className="mt-1.5 flex flex-wrap gap-2">
                  {files.map((f, n) => (
                    <div key={`${f.name}-${n}`} className="relative">
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img src={URL.createObjectURL(f)} alt={f.name} className="h-16 w-16 rounded-md border border-line object-cover" />
                      <button type="button" aria-label={`Remove ${f.name}`} onClick={() => setFiles(files.filter((_, i) => i !== n))} className="absolute -right-1.5 -top-1.5 h-5 w-5 rounded-full bg-ink text-xs leading-5 text-white">×</button>
                    </div>
                  ))}
                  {files.length < 5 && <button type="button" onClick={() => picker.current?.click()} className="h-16 w-16 rounded-md border border-dashed border-line text-xs text-muted hover:bg-cream">+ Add</button>}
                </div>
                <input ref={picker} type="file" multiple accept="image/jpeg,image/png,image/webp" className="sr-only" onChange={(e) => { setFiles([...files, ...Array.from(e.target.files ?? [])].slice(0, 5)); e.target.value = ""; }} />
              </div>
            )}
            <ErrorNote message={formError} />
            <div className="flex justify-end gap-2"><Button variant="ghost" onClick={() => setDraft(null)}>Cancel</Button><Button onClick={save}>Save</Button></div>
          </div>
        )}
      </Modal>
    </div>
  );
}
