"use client";
import Link from "next/link";
import { useRef, useState } from "react";
import { api, photoLimit, photoTooLarge } from "@/lib/api";
import { dishDescription } from "@/lib/dishes";
import { photoChanges, savePortionPhotos } from "@/lib/portionPhotos";
import { money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Item } from "@/lib/types";
import { Select } from "@/components/Select";
import { Gallery } from "@/components/Gallery";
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
  const [filter, setFilter] = useState("Available");
  const [query, setQuery] = useState("");
  const [removing, setRemoving] = useState<Item | null>(null);
  const [sizing, setSizing] = useState<Item | null>(null);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const picker = useRef<HTMLInputElement>(null);

  const remove = async () => {
    if (!removing || busy) return;
    setBusy(true);
    setFormError(null);
    try {
      await api(`/admin/items/${removing.id}`, { method: "DELETE" });
      setNotice(`${removing.name} removed from the catalogue and upcoming menus.`);
      setRemoving(null);
      reload();
    } catch (e) {
      setFormError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const save = async () => {
    if (!draft || busy) return;
    setFormError(null);
    if (!draft.name.trim()) return setFormError("Enter an item name.");
    const price = Math.round(Number(draft.price) * 100);
    if (!/^\d+(\.\d{1,2})?$/.test(draft.price.trim()) || price > 2147483647) return setFormError("Enter a price like 14.50");
    const original = data?.items.find((i) => i.id === draft.id)?.description.trimStart() ?? "";
    const credits = original.slice(dishDescription(original).length);
    const body = { name: draft.name.trim(), description: draft.description.trim() + credits, kind: draft.kind, price_cents: price, active: draft.active };
    setBusy(true);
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
      setNotice(body.name + " saved.");
      if (!draft.id) { setQuery(""); setFilter("All"); }
      setDraft(null);
      reload();
    } catch (e) {
      if (createdId) {
        setDraft(null);
        setNotice("Item created but hidden. Check its photos and availability. " + (e as Error).message);
        reload();
      }
      setFormError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if (!data) return error ? <><ErrorNote message={error} /><Button onClick={reload}>Retry</Button></> : <Loading />;
  const editing = draft?.id ? data.items.find((i) => i.id === draft.id) : undefined;
  const missing = photoChanges(data.items);
  const fillPhotos = async () => {
    setBusy(true);
    try {
      await savePortionPhotos(missing);
      setNotice("Empty galleries filled for " + missing.length + " portions.");
    } catch (e) {
      setNotice((e as Error).message);
    } finally {
      reload();
      setBusy(false);
    }
  };
  const visible = data.items.filter((i) => {
    if (!i.name.toLowerCase().includes(query.trim().toLowerCase())) return false;
    if (filter === "Available") return i.active;
    if (filter === "Hidden") return !i.active;
    if (filter === "Thalis") return i.kind === "thali";
    if (filter === "Singles") return i.kind === "item";
    return true;
  });
  const usedIn = removing ? data.items.filter((i) => i.sizes.some((s) => s.components.some((c) => c.item_id === removing.id))) : [];
  const sized = draft?.kind === "thali" && !!editing?.sizes.length;
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div><h1 className="text-2xl font-semibold">Items &amp; thalis</h1>
          <p className="mt-1 text-muted">Manage dishes here. Choose selling dates in the <Link className="underline" href="/admin/menu">menu planner</Link>.</p>
        </div>
        <Button onClick={() => { setFormError(null); setFiles([]); setDraft(blank); }}>Add item</Button>
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-0 flex-1 basis-64">
          <input type="search" className={inputCls} aria-label="Search items" placeholder="Search items and thalis" value={query} onChange={(e) => setQuery(e.target.value)} />
        </div>
        <div role="group" aria-label="Filter items" className="flex flex-wrap gap-1 rounded-xl border border-line bg-paper p-1">
          {["Available", "All", "Singles", "Thalis", "Hidden"].map((label) => (
            <button key={label} aria-pressed={filter === label} onClick={() => setFilter(label)}
              className="min-h-10 rounded-lg px-2 text-sm font-medium text-muted hover:bg-cream aria-pressed:bg-ink aria-pressed:text-paper sm:px-4">
              {label}
            </button>
          ))}
        </div>
      </div>
      {missing.length > 0 && <div className="flex flex-wrap items-center gap-2 text-sm text-muted">
        <Button size="sm" variant="soft" disabled={busy} onClick={fillPhotos}>Fill missing photos ({missing.length})</Button>
        Copy the first available gallery for each dish to its empty portions, including hidden ones.
      </div>}
      <ErrorNote message={error} />
      {notice && <p role="status">{notice}</p>}
      <Card className="divide-y divide-line p-0">
        {!visible.length && <p className="p-4 text-muted">{data.items.length ? "No matches. Try another name or filter." : "Add your first item to start planning menus."}</p>}
        {visible.map((i) => (
          <div key={i.id} className="flex flex-wrap items-center gap-3 p-4 hover:bg-cream/40">
            <Photo itemKey={i.photo_key} name={i.name} kind={i.kind} className="size-16 rounded-xl" />
            <div className="min-w-0 flex-1 basis-36">
              <h2 className="font-semibold wrap-anywhere">{i.name}</h2>
              <div className="mt-1 flex flex-wrap items-center gap-2 text-sm">
                {i.sizes.length > 0 && "From "}{money(i.price_cents)}
                {i.kind === "thali" && <Chip tone="brand">Thali</Chip>}{!i.active && <Chip tone="bad">Hidden</Chip>}
              </div>
            </div>
            <div role="group" aria-label={i.name} className="flex flex-wrap items-center gap-2">
              <Button size="sm" variant="soft" onClick={() => { setFormError(null); setDraft({ id: i.id, name: i.name, description: dishDescription(i.description), kind: i.kind, price: (i.price_cents / 100).toFixed(2), active: i.active }); }}>Edit</Button>
              {i.kind === "thali" && <Button size="sm" variant="ghost" onClick={() => setSizing(i)}>Sizes &amp; prices</Button>}
              <Button size="sm" variant="ghost" onClick={() => setGallery(i.id)}>Photos ({i.photos.length})</Button>
              <Link href={`/admin/recipes?item=${encodeURIComponent(i.id)}`} className="inline-flex min-h-9 items-center rounded-lg border border-line bg-paper px-3 text-sm font-semibold hover:bg-cream">Recipe</Link>
              <Button size="sm" variant="ghost" className="border-transparent text-chili" onClick={() => { setFormError(null); setRemoving(i); }}>Delete</Button>
            </div>
          </div>
        ))}
      </Card>
      <Modal open={!!sizing} onClose={() => setSizing(null)} title={sizing?.name ?? "Sizes"}>
        {sizing && <SizesEditor key={sizing.id} item={sizing} singles={data.items.filter((i) => i.kind === "item")} onChanged={reload} />}
      </Modal>
      <Modal open={!!removing} onClose={() => !busy && setRemoving(null)} title={`Delete ${removing?.name}?`}>
        {usedIn.length ? <p>Remove this item under Sizes &amp; prices in {usedIn.map((i) => i.name).join(", ")} before deleting it.</p> :
        <p>This removes the item and its recipe from the catalogue and all upcoming menus. Existing orders stay unchanged.</p>}
        <p className="my-3 text-sm text-muted">For a temporary break, cancel and turn off availability under Edit.</p>
        <ErrorNote message={formError} />
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="ghost" disabled={busy} onClick={() => setRemoving(null)}>Cancel</Button>
          <Button variant="danger" disabled={busy || !!usedIn.length} onClick={remove}>{busy ? "Deleting…" : "Delete item"}</Button>
        </div>
      </Modal>
      <Gallery items={data.items} item={data.items.find((i) => i.id === gallery) ?? null} onClose={() => setGallery(null)} onChanged={reload} />
      <Modal open={!!draft} onClose={() => !busy && setDraft(null)} title={draft?.id ? "Edit item" : "New item"}>
        {draft && (
          <fieldset disabled={busy} className="min-w-0 space-y-3">
            <Field label="Name"><input className={inputCls} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} /></Field>
            <Field label="Description"><textarea className={inputCls} rows={2} value={draft.description} onChange={(e) => setDraft({ ...draft, description: e.target.value })} /></Field>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Type"><Select label="Type" value={draft.kind} onChange={(v) => setDraft({ ...draft, kind: v as "item" | "thali" })} options={[{ value: "item", label: "Single item" }, { value: "thali", label: "Thali" }]} /></Field>
              {sized ? <p className="text-sm text-muted">Set prices under Sizes &amp; prices.</p> : <Field label="Price (AUD)"><input className={inputCls} inputMode="decimal" placeholder="14.50" value={draft.price} onChange={(e) => setDraft({ ...draft, price: e.target.value })} /></Field>}
            </div>
            <label className="flex items-center gap-2"><input type="checkbox" className="h-4 w-4 accent-[#1f4d3a]" checked={draft.active} onChange={(e) => setDraft({ ...draft, active: e.target.checked })} /> Available to customers</label>
            {!!editing?.sizes.length && draft.kind === "item" && <p className="text-chili">Saving as a single item removes all sizes and components.</p>}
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
            <div className="flex justify-end gap-2"><Button variant="ghost" onClick={() => setDraft(null)}>Cancel</Button><Button onClick={save}>{busy ? "Saving…" : draft.id ? "Save changes" : "Create item"}</Button></div>
          </fieldset>
        )}
      </Modal>
    </div>
  );
}
