"use client";

import { useState } from "react";
import { Copy, ExternalLink, MessageCircle } from "lucide-react";
import { Button, ErrorNote, Field, inputCls, Modal } from "@/components/ui";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { channels, root, type Campaign } from "./workspace";

const endpoint = root + "/review-group";

export function ReviewGroup({ saved, reload }: { saved: boolean; reload: () => void }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  return <div className="space-y-2 border-y border-line py-3">
    <h3 className="flex items-center gap-2 font-semibold"><MessageCircle size={17} />WhatsApp review group</h3>
    <p className="text-xs text-muted">{saved ? "Private invite saved. Use Review in WhatsApp on a draft." :
      "Save a private group for draft feedback. An owner sends each message."}</p>
    <Button size="sm" variant="ghost" onClick={() => { setError(""); setOpen(true); }}>
      {saved ? "Change review group" : "Set up review group"}
    </Button>
    {open && <Modal open title="WhatsApp review group" onClose={() => { if (!busy) setOpen(false); }}>
      <form className="space-y-4 text-sm" autoComplete="off" onSubmit={async e => {
        e.preventDefault();
        if (busy) return;
        const invite = String(new FormData(e.currentTarget).get("invite")).trim();
        setBusy(true);
        setError("");
        try {
          await api(endpoint, { method: "PUT", body: { invite } });
          reload();
          setOpen(false);
        } catch (err) { setError((err as Error).message); } finally { setBusy(false); }
      }}>
        <p>{saved ? "This replaces the invite for all owners. " : ""}Only owners can open the saved link. Check the group membership before sharing drafts.</p>
        <Field label="Private WhatsApp invite" hint="Paste the group invite from WhatsApp. It will be encrypted when saved.">
          <input required type="password" name="invite" maxLength={180} autoComplete="off" className={inputCls} />
        </Field>
        <label className="flex items-start gap-2"><input type="checkbox" required />Only reviewers can access this group</label>
        <ErrorNote message={error} />
        <Button type="submit" disabled={busy}>{busy ? "Saving…" : "Save review group"}</Button>
      </form>
    </Modal>}
  </div>;
}

function GroupLink() {
  const { data, error, reload } = useLoad(() => api<{ invite: string }>(endpoint), "");
  if (error || (data && !/^https:\/\/chat\.whatsapp\.com\/[A-Za-z0-9_-]{22}$/.test(data.invite))) {
    return <Button variant="ghost" onClick={reload}>Retry loading group</Button>;
  }
  if (!data) return <span role="status">Loading group…</span>;
  return <a href={data.invite} target="_blank" rel="noopener noreferrer" referrerPolicy="no-referrer"
    className="inline-flex min-h-11 items-center gap-2 font-semibold text-brand underline underline-offset-4">
    Open review group <ExternalLink size={16} aria-hidden />
  </a>;
}

export function ReviewMessage({ post }: { post: Campaign }) {
  const [open, setOpen] = useState(false);
  const [notice, setNotice] = useState("");
  const text = [
    "Mother’s Den · Draft for review only · " + channels[post.channel] + " · v" + post.revision,
    post.copy,
    "Please check the wording and menu. Approve or request changes in Admin.",
    "https://admin-mothersden.fe3dr.com/admin/marketing",
  ].join("\n\n");
  return <>
    <Button variant="soft" size="sm" onClick={() => { setNotice(""); setOpen(true); }}>
      <MessageCircle size={16} />Review in WhatsApp
    </Button>
    {open && <Modal open title="Review in WhatsApp" onClose={() => setOpen(false)}>
      <div className="space-y-4 text-sm">
        <Field label="Review message">
          <textarea className={inputCls} rows={8} readOnly value={text} onFocus={e => e.currentTarget.select()} />
        </Field>
        <p>Copy the text, open the private group and check the recipients before pasting and sending. WhatsApp replies stay in the chat.</p>
        {post.image && <p>Review the photo in Admin. Only text is copied.</p>}
        <div className="flex flex-wrap items-center gap-4">
          <Button onClick={async () => {
            try {
              await navigator.clipboard.writeText(text);
              setNotice("Copied. Paste the message into the review group.");
            } catch { setNotice("Select the message above and copy it manually."); }
          }}><Copy size={16} />Copy message</Button>
          <GroupLink />
        </div>
        <p role="status">{notice}</p>
      </div>
    </Modal>}
  </>;
}
