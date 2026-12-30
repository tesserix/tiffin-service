"use client";
import { useEffect, useState, type FormEvent } from "react";
import { Button, ErrorNote, Field, inputCls } from "@/components/ui";
import { api } from "@/lib/api";
import { root, type Status } from "./workspace";

const names = { drive: "Google Drive", facebook: "Facebook Page", whatsapp: "WhatsApp Business" };
type Provider = keyof typeof names;
const pending = "md.marketing.oauth";
const path = (provider: Provider) => root + "/connections/" + provider;

export function ConsentResult({ reload }: { reload: () => void }) {
  const [message, setMessage] = useState("");
  useEffect(() => {
    async function finish() {
      const q = new URLSearchParams(location.search);
      if (!q.has("code") && !q.has("error")) return;
      history.replaceState(history.state, "", location.pathname);
      const state = q.get("state");
      const code = q.get("code");
      try {
        const [provider, expected] = (sessionStorage.getItem(pending) || "").split(":");
        if ((provider !== "drive" && provider !== "facebook" && provider !== "whatsapp") ||
          !state || state !== expected || q.get("provider") !== (provider === "drive" ? null : "meta")) {
          setMessage("This sign-in does not match this tab. Start again in Manage connections.");
          return;
        }
        sessionStorage.removeItem(pending);
        if (q.has("error") || !code) {
          setMessage("Authorization cancelled. Your connection is unchanged.");
          return;
        }
        setMessage("Checking access…");
        await api(path(provider) + "/finish", { body: { state, code } });
        setMessage(names[provider] + " connected.");
        reload();
      } catch {
        setMessage("Could not confirm access. Check the account and destination, then reconnect in Manage connections.");
      }
    }
    void finish();
  }, [reload]);
  return message ? <p role="status" className="rounded-xl bg-cream p-3 text-sm">{message}</p> : null;
}

function folderID(input: string) {
  if (/^[\w-]{1,180}$/.test(input)) return input;
  const folder = new URL(input);
  const match = folder.pathname.match(/^\/drive\/(?:u\/\d+\/)?folders\/([\w-]{1,180})\/?$/);
  if (folder.origin !== "https://drive.google.com" || !match) throw new Error("Enter a Google Drive folder link or ID.");
  return match[1];
}

export function Authorize({ status, reload }: { status: Status; reload: () => void }) {
  const [provider, select] = useState<Provider>("drive");
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const ready = status[`${provider}_app` as const];
  const saved = provider === "drive" ? status.drive : provider === "facebook" ? status.facebook_saved : status.whatsapp_saved;
  const title = names[provider];

  async function connect(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !ready) return;
    const form = new FormData(event.currentTarget);
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const target = String(form.get("target")).trim();
      const { url } = await api<{ url: string }>(path(provider) + "/start", {
        body: { target: provider === "drive" ? folderID(target) : target, group: form.get("group") || "" },
      });
      const next = new URL(url);
      const state = next.searchParams.get("state");
      if (!state || next.origin !== (provider === "drive" ? "https://accounts.google.com" : "https://www.facebook.com")) {
        throw new Error("Unexpected sign-in address.");
      }
      sessionStorage.setItem(pending, provider + ":" + state);
      location.assign(next.href);
    } catch (e) {
      setError(e instanceof TypeError ? "Check the destination and your connection, then try again." : (e as Error).message);
      setBusy(false);
    }
  }

  async function disconnect() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await api(path(provider), { method: "DELETE" });
      setMessage(title + " disconnected.");
      setConfirm(false);
      reload();
    } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }

  return <div className="space-y-3 text-sm">
    <Field label="Shared account">
      <select className={inputCls} disabled={busy} value={provider} onChange={e => {
        select(e.target.value as Provider); setError(""); setConfirm(false); setMessage("");
      }}>
        {Object.entries(names).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
      </select>
    </Field>
    {!ready && <p className="rounded-xl bg-cream p-3">Register the {title} app once in Advanced setup. Owners can then sign in here.</p>}
    {ready && !confirm && <form key={provider} className="space-y-3" onSubmit={connect}>
      {provider === "drive" ? <>
        <p>Google grants read access to all files this account can see. Use a dedicated account with only the marketing folder shared. We import from that folder only.</p>
        <label className="flex items-start gap-2"><input type="checkbox" name="group" value="export" />
          Allow the app to create files in this folder after the author and another owner approve. Anyone with folder access can see exported photos. Leave unchecked for read-only access.</label>
        <Field label="Drive folder link or ID"><input name="target" required className={inputCls} /></Field>
      </> : <>
        <p>{provider === "facebook" ? "Sign in as a Page manager. Publishing stays under owner approval." :
          "Use an existing Business phone and an eligible Cloud API group. We verify the phone only. Share ordinary groups manually."}</p>
        <Field label={provider === "facebook" ? "Page ID" : "Phone number ID"}><input name="target" required inputMode="numeric" pattern="[0-9]+" className={inputCls} /></Field>
        {provider === "whatsapp" && <Field label="Group ID"><input name="group" required className={inputCls} /></Field>}
      </>}
      {saved && <label className="block"><input type="checkbox" required /> Replace this connection for all owners</label>}
      <Button type="submit" disabled={busy}>{busy ? "Connecting…" : (saved ? "Reconnect " : "Connect ") + title}</Button>
    </form>}
    {saved && (confirm ? <div className="space-y-2">
      <p>Remove this connection for every owner? This stops future access from the CRM. Revoke the app separately in your provider account.</p>
      <Button disabled={busy} onClick={disconnect}>Confirm disconnect</Button>
      <Button variant="ghost" disabled={busy} onClick={() => setConfirm(false)}>Cancel</Button>
    </div> : <Button variant="ghost" disabled={busy} onClick={() => setConfirm(true)}>Disconnect {title}</Button>)}
    <ErrorNote message={error} />
    <p role="status">{message}</p>
  </div>;
}
