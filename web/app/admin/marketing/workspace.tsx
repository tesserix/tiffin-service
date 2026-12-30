"use client";
import { useEffect, useState } from "react";
import { api, requestHeaders } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { useDecision } from "@/components/Decision";
import { Select } from "@/components/Select";
import { Button, ErrorNote, Field, inputCls, Loading, Modal } from "@/components/ui";

export const root = "/admin/marketing";
export const channels = { whatsapp: "WhatsApp", facebook: "Facebook" };
export type Status = {
  models?: string[] | null; draft_cents?: number;
  drive_export?: boolean; review_group?: boolean; drive_app?: boolean; facebook_app?: boolean; whatsapp_app?: boolean;
  facebook_saved?: boolean; whatsapp_saved?: boolean; agent_saved?: boolean;
  agent: boolean; drive: boolean; facebook: string; whatsapp: string; chatgpt: boolean; claude: boolean;
};
export type Campaign = {
  id: string; revision: number; channel: keyof typeof channels; brief: string; copy: string; review: string;
  exported?: boolean; image: string; destination: string; source: string; scheduled: string | null; state: string; ready: boolean;
  receipt: string; expired: boolean; team_changed: boolean;
  events: { revision: number; action: string; name: string; mine: boolean; comment: string; created: string }[];
};
type Asset = { key: string; name: string; kind: string };

export function Photo({ file }: { file: string }) {
  const [preview, setPreview] = useState<{ file: string; url: string } | null>(null);
  useEffect(() => {
    const request = new AbortController();
    let url = "";
    void fetch("/api/v1" + root + "/assets?image=" + encodeURIComponent(file), {
      headers: requestHeaders(), cache: "no-store", signal: request.signal,
    }).then(async r => {
      if (!r.ok) throw new Error();
      const blob = await r.blob();
      if (request.signal.aborted) return;
      url = URL.createObjectURL(blob);
      setPreview({ file, url });
    }).catch(() => { if (!request.signal.aborted) setPreview({ file, url: "" }); });
    return () => { request.abort(); if (url) URL.revokeObjectURL(url); };
  }, [file]);
  if (preview?.file !== file) return <Loading />;
  if (!preview.url) return <ErrorNote message="Photo unavailable or changed. Choose a current version before approval." />;
  return <figure>
    {/* eslint-disable-next-line @next/next/no-img-element */}
    <img src={preview.url} alt="Campaign attachment" className="max-h-96 w-full rounded-xl object-contain" />
    <a href={preview.url} download="mothersden-meal" className="text-sm underline">Download photo</a>
  </figure>;
}

function Library({ selected, change }: { selected: Record<string, string>; change: (kind: string, value: string) => void }) {
  const files = useLoad(() => api<{ assets: Asset[] }>(root + "/assets"), "");
  if (files.error) return <><ErrorNote message={files.error} /><Button variant="ghost" onClick={files.reload}>Retry Drive</Button></>;
  if (!files.data) return <Loading />;
  return <div className="space-y-2">
    <p className="text-sm font-semibold">Brand library · Google Drive</p>
    {Object.entries({ template: "Template", skill: "Writing guidance", image: "Post photo" }).map(([key, label]) =>
      <Field key={key} label={label}><Select label={label} value={selected[key]} onChange={value => change(key, value)}
        options={[{ value: "", label: "None" }, ...files.data!.assets.filter(a => a.kind === key).map(a => ({ value: a.key, label: a.name }))]} /></Field>)}
    <p className="text-xs text-muted">Only the selected text and public menu go to the agent. Photos attach to the post.</p>
  </div>;
}

export function Composer({ post, status, close, done, initialBrief }: {
  initialBrief?: string; post?: Campaign; status: Status; close: () => void; done: () => void;
}) {
  const decide = useDecision();
  const [id] = useState(() => post?.id ?? crypto.randomUUID());
  const [channel, setChannel] = useState<keyof typeof channels>(post?.channel ?? "whatsapp");
  const [brief, setBrief] = useState(post?.brief ?? initialBrief ?? "");
  const [copy, setCopy] = useState(post?.copy ?? "");
  const [review, setReview] = useState(post?.review ?? "");
  const [options, setOptions] = useState<string[]>([]);
  const [held, setHeld] = useState(false);
  const [rights, setRights] = useState(false);
  const [files, setFiles] = useState<Record<string, string>>({ template: "", skill: "", image: post?.image ?? "" });
  const [time, setTime] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const limit = channel === "whatsapp" ? 3000 : 400;
  const destination = status[channel];
  async function upload(file?: File) {
    if (!file || busy) return;
    if (!["image/jpeg", "image/png"].includes(file.type) || file.size > 4 * 1024 * 1024) {
      setError("Choose a JPEG or PNG up to 4 MB.");
      return;
    }
    setBusy("photo");
    setError("");
    try {
      const response = await fetch("/api/v1" + root + "/photos", {
        method: "POST", headers: { ...requestHeaders(), "Content-Type": file.type }, body: file,
      });
      if (!response.ok) throw new Error("Photo unavailable. Try a smaller JPEG or PNG.");
      const { key } = await response.json();
      setRights(false);
      setFiles(previous => ({ ...previous, image: key }));
    } catch (e) { setError((e as Error).message); } finally { setBusy(""); }
  }
  async function submit(generate: boolean) {
    if (busy) return;
    if (generate && copy && !await decide({ title: "Replace this draft?", message: "Generating again replaces the text in this editor.", action: "Generate" })) return;
    setError("");
    setBusy(generate ? "draft" : "save");
    try {
      if (generate) {
        const d = await api<{ copy: string; review: string; alternative: string; held: boolean }>(root + "/draft", { body: { brief, channel, template: files.template, skill: files.skill } });
        setOptions([d.copy, d.alternative].filter(Boolean));
        setHeld(d.held);
        setCopy(d.copy);
        setReview(d.review);
      } else {
        await api(root, { body: { id, action: "save", revision: post?.revision ?? 0, brief, channel, copy, review, image: files.image,
          scheduled: destination && time ? new Date(time).toISOString() : null } });
        done();
      }
    } catch (e) { setError((e as Error).message); } finally { setBusy(""); }
  }
  async function dismiss() {
    if (busy) return;
    if ((brief || copy) && !await decide({ title: "Discard changes?", message: "Your unsaved draft will be lost.", action: "Discard", danger: true })) return;
    close();
  }
  return <Modal open title={post ? "Revise campaign" : "New campaign"} onClose={dismiss}>
    <fieldset onPaste={e => {
      const file = e.clipboardData.files[0];
      if (file) { e.preventDefault(); void upload(file); }
    }} disabled={!!busy} className="min-w-0 space-y-4">
      <div className="flex gap-2">
        {(Object.keys(channels) as (keyof typeof channels)[]).map(c =>
          <Button key={c} variant={channel === c ? "soft" : "ghost"} aria-pressed={channel === c}
            onClick={() => { setChannel(c); setTime(""); }}>{channels[c]}</Button>)}
      </div>
      <Field label="Campaign brief"><textarea className={inputCls} rows={3} value={brief} maxLength={1000}
        placeholder="Invite Melbourne families to see this week’s lunch menu. Keep it warm and short."
        onChange={e => setBrief(e.target.value)} /></Field>
      <p className="text-xs text-muted">Keep customer names, addresses and private orders out of the brief.</p>
      {status.drive && <Library selected={files} change={(key, value) => { if (key === "image") setRights(false); setFiles({ ...files, [key]: value }); }} />}
      <div className="space-y-2 rounded-xl border border-line p-3 text-sm">
        <Field label="Private draft photo" hint="Select or paste a JPEG or PNG up to 4 MB. Only owners can review it here.">
          <input className={inputCls} type="file" accept="image/png,image/jpeg" onChange={e => {
            void upload(e.currentTarget.files?.[0]); e.currentTarget.value = "";
          }} />
        </Field>
        {busy === "photo" && <span role="status">Preparing private photo…</span>}
        {files.image.startsWith("private:") && <strong>Private · Awaiting owner approval</strong>}
      </div>
      {files.image && <><Photo file={files.image} /><label className="flex items-start gap-2 text-sm"><input type="checkbox" checked={rights} onChange={e => setRights(e.target.checked)} />We have permission to use this photo and it matches the meal.</label><Button size="sm" variant="ghost" onClick={() => setFiles({ ...files, image: "" })}>Remove photo</Button></>}
      {status.agent ? <Button variant="soft" disabled={!brief.trim() || !!busy} onClick={() => submit(true)}>
        {busy === "draft" ? "Reviewing menu…" : "Generate and review"}</Button> :
        <p className="rounded-xl bg-cream p-3 text-sm">AI drafting is not configured. Write a post or save the brief for later.</p>}
      {review && <div className="rounded-xl bg-amber-50 p-3 text-sm"><strong>Review of the generated draft</strong><p className="whitespace-pre-wrap break-words">{review}</p></div>}
      {options.length > 1 && <div className="space-y-2"><p className="text-sm font-semibold">Choose an opening</p>
        {options.map((text, index) => <Button key={index} variant={copy === text ? "soft" : "ghost"} aria-pressed={copy === text}
          onClick={() => setCopy(text)}>{index ? "B" : "A"} · {text.split("\n")[0]}</Button>)}</div>}
      {held && <p role="alert" className="text-sm text-chili">This draft needs changes. Update the brief and generate again, or clear the post text to save only the brief.</p>}
      <Field label="Post text"><textarea rows={4} className={inputCls} value={copy} onChange={e => { setCopy(e.target.value); setReview(""); }} /></Field>
      <p className="text-xs text-muted">{Array.from(copy).length} / {limit} characters · Use https://mothersden.fe3dr.com/ for orders.</p>
      {destination ? <Field label="Publish after approval (optional)" hint="Your browser’s time zone. Leave blank to publish manually.">
        <input type="datetime-local" className={inputCls} value={time} onChange={e => setTime(e.target.value)} /></Field> :
        <p className="text-sm text-muted">Manual sharing only. An owner can copy the approved post.</p>}
      {post && <p className="text-sm">Saving starts a new review and clears previous approvals and scheduling.</p>}
      <ErrorNote message={error} />
      <Button disabled={!!busy || (!!files.image && !rights) || (held && !!copy.trim()) || !brief.trim() || Array.from(copy).length > limit || (!!time && !copy.trim())} onClick={() => submit(false)}>
        {busy === "save" ? "Saving…" : copy.trim() ? "Submit for review" : "Save brief"}</Button>
    </fieldset>
  </Modal>;
}
