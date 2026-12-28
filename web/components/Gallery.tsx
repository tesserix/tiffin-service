"use client";
import { useRef, useState } from "react";
import { api, photoLimit, photoTooLarge } from "@/lib/api";
import { photoChanges, savePortionPhotos } from "@/lib/portionPhotos";
import type { Item } from "@/lib/types";
import { Button, ErrorNote, Modal } from "@/components/ui";

const MAX = 5;

export function PhotoManager({ item, items = [], onChanged }: { item: Item; items?: Item[]; onChanged: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const changes = photoChanges(items, item);
  const [saved, setSaved] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const photos = item.photos;

  const run = async (fn: () => Promise<unknown>) => {
    setSaved(false);
    setBusy(true);
    setError(null);
    try {
      await fn();

    } catch (e) {
      setError((e as Error).message);
    } finally {
      onChanged();
      setBusy(false);
    }
  };
  const add = (files: FileList | null) => {
    if (!files) return;
    const room = MAX - photos.length;
    const picked = Array.from(files).slice(0, room);
    if (picked.some(photoTooLarge)) return setError(`Choose photos up to ${photoLimit} MB each.`);
    if (files.length > room) setError(`Only ${room} more photo${room === 1 ? "" : "s"} fit; the rest were skipped.`);
    void run(async () => {
      for (const f of picked) {
        const form = new FormData();
        form.append("file", f);
        await api(`/admin/items/${item.id}/photos`, { form });
      }
    });
  };
  const cover = (key: string) => run(() => api(`/admin/items/${item.id}/photos`, { method: "PUT", body: { keys: [key, ...photos.filter((k) => k !== key)] } }));
  const remove = (key: string) => run(() => api(`/admin/items/${item.id}/photos/${encodeURIComponent(key)}`, { method: "DELETE" }));
  const onlyOne = photos.length === 1 && item.active;

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted">{photos.length} of {MAX} photos. The first is the cover.{item.active ? " An available item must keep at least 1." : ""}</p>
      <ul className="grid grid-cols-3 gap-3">
        {photos.map((k, n) => (
          <li key={k} className="overflow-hidden rounded-md border border-line">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={`/media/${k}`} alt={`${item.name} photo ${n + 1}`} className="aspect-square w-full object-cover" />
            <div className="flex items-center justify-between gap-1 p-1.5 text-xs">
              {n === 0 ? <span className="font-medium text-brand">Cover</span> : <button type="button" disabled={busy} onClick={() => cover(k)} className="text-muted hover:text-ink">Make cover</button>}
              <button type="button" disabled={busy || onlyOne} onClick={() => remove(k)} title={onlyOne ? "An available item needs at least 1 photo" : undefined} className="text-chili hover:underline disabled:text-muted/50 disabled:no-underline">Remove</button>
            </div>
          </li>
        ))}
        {photos.length < MAX && (
          <li>
            <button type="button" disabled={busy} onClick={() => input.current?.click()} className="flex aspect-square w-full items-center justify-center rounded-md border border-dashed border-line text-sm text-muted hover:bg-cream">{busy ? "Uploading…" : "+ Add photo"}</button>
          </li>
        )}
      </ul>
      <input ref={input} type="file" multiple accept="image/jpeg,image/png,image/webp" className="sr-only" onChange={(e) => { add(e.target.files); e.target.value = ""; }} />
      {changes.length > 0 && <div className="space-y-2 rounded-xl bg-cream p-3 text-sm">
        <p>Replace the galleries for {changes.map(c => c.item.name).join(", ")} with these photos, in this order.</p>
        <Button variant="soft" disabled={busy} onClick={() => run(async () => {
          await savePortionPhotos(changes);
          setSaved(true);
        })}>Sync portion photos</Button>
      </div>}
      {saved && <p role="status">Portion photos saved.</p>}
      <ErrorNote message={error} />
    </div>
  );
}

export function Gallery({ item, items, onClose, onChanged }: { items?: Item[]; item: Item | null; onClose: () => void; onChanged: () => void }) {
  return (
    <Modal open={!!item} onClose={onClose} title={item ? `Photos · ${item.name}` : "Photos"}>
      {item && (
        <div className="space-y-4">
          <PhotoManager items={items} item={item} onChanged={onChanged} />
          <div className="flex justify-end"><Button onClick={onClose}>Done</Button></div>
        </div>
      )}
    </Modal>
  );
}
