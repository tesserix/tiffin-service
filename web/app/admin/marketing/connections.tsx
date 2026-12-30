"use client";

import { useState, type FormEvent } from "react";
import { Button, ErrorNote, Field, inputCls, Modal } from "@/components/ui";
import { api } from "@/lib/api";
import { root, type Status } from "./workspace";
import { Authorize } from "./authorize";

const providers = {
  drive_app: { title: "Google Drive app", fields: { client: "OAuth client ID", secret: "OAuth client secret" },
    help: "One-time registration. Use a web client with Drive API enabled. Register https://admin-mothersden.fe3dr.com/admin/marketing as the redirect URI." },
  facebook_app: { title: "Facebook Page app", fields: { client: "App ID", secret: "App secret", version: "Graph API version" },
    help: "Register https://admin-mothersden.fe3dr.com/admin/marketing?provider=meta for Facebook Login. Request Pages access and use a supported version such as v25.0." },
  whatsapp_app: { title: "WhatsApp Business app", fields: { client: "App ID", secret: "App secret", version: "Graph API version", config: "Login for Business configuration ID" },
    help: "Use Login for Business with access to the existing phone. Register https://admin-mothersden.fe3dr.com/admin/marketing?provider=meta for the redirect." },
  drive: { title: "Google Drive", fields: { folder: "Drive folder ID", client: "Google client ID", secret: "Google client secret", refresh: "Google refresh token" },
    help: "Use a dedicated read-only Google integration with access to the marketing folder. Enter the folder ID from its Drive link." },
  agent: { title: "Drafting agent", fields: { token: "Worker access token" },
    help: "Use the shared access token for the private drafting service. Its HTTPS address is set during deployment. Keep Solo provider keys on the worker." },
  facebook: { title: "Facebook Page", fields: { page: "Facebook Page ID", version: "Graph API version", token: "Page access token" },
    help: "Use a numeric Page ID and a supported API version such as v25.0. Saving credentials alone does not enable posting." },
  whatsapp: { title: "WhatsApp", fields: { phone: "Business phone number ID", group: "Cloud API group ID", version: "Graph API version", token: "Business access token" },
    help: "Use an eligible API-created group and a version such as v25.0. Ordinary group invite links require manual sharing." },
  claude: { title: "Claude", fields: { callback: "Claude OAuth callback URL" },
    help: "Use the exact HTTPS redirect from the registered Claude connector. Owners then approve access under My assistants." },
  chatgpt: { title: "ChatGPT", fields: { callback: "ChatGPT OAuth callback URL" },
    help: "Use the exact HTTPS redirect from the registered ChatGPT connector. Personal subscriptions do not pay for background drafting." },
};
type Provider = keyof typeof providers;

function Setup({ status, reload }: { status: Status; reload: () => void }) {
  const [provider, select] = useState<Provider>("drive_app");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const current = providers[provider];
  const saved = status[provider] || (provider === "agent" && status.agent_saved) ||
    (provider === "facebook" && status.facebook_saved) || (provider === "whatsapp" && status.whatsapp_saved);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const form = event.currentTarget;
    const body = Object.fromEntries(new FormData(form));
    setBusy(true);
    setMessage("");
    setError("");
    try {
      await api(root + "/connections/" + provider, { method: "PUT", body });
      form.reset();
      setMessage("Connection saved securely.");
      reload();
    } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }
  return <form autoComplete="off" className="space-y-4" onSubmit={submit}>
    <Field label="Integration">
      <select aria-label="Integration" className={inputCls} value={provider} disabled={busy} onChange={e => {
        setMessage(""); setError(""); select(e.target.value as Provider);
      }}>
        {Object.entries(providers).map(([key, p]) => <option key={key} value={key}>{p.title}</option>)}
      </select>
    </Field>
    <p className="break-words text-sm">{current.help}</p>
    <fieldset className="min-w-0 space-y-3" key={provider} disabled={busy}>
      {Object.entries(current.fields).map(([name, label]) =>
        <Field key={name} label={label}><input name={name} className={inputCls} required maxLength={8192}
          spellCheck={false} autoComplete="off" autoCapitalize="none"
          type={["secret", "token", "refresh"].includes(name) ? "password" : name === "callback" ? "url" : "text"} /></Field>)}
      {saved && <label className="flex items-start gap-2 text-sm"><input required type="checkbox" />Replace the saved {current.title} settings for all owners</label>}
    </fieldset>
    <p className="text-xs text-muted">Values are encrypted and cannot be viewed here after saving. Saving does not verify access with the provider.</p>
    <ErrorNote message={error} />
    <p role="status">{message}</p>
    <Button disabled={busy} type="submit">{busy ? "Saving…" : "Save connection"}</Button>
  </form>;
}

export function ManageConnections({ status, reload }: { status: Status; reload: () => void }) {
  const [open, setOpen] = useState(false);
  return <>
    <Button size="sm" variant="ghost" onClick={() => setOpen(true)}>Manage connections</Button>
    {open && <Modal open title="Marketing connections" onClose={() => setOpen(false)}>
      <Authorize status={status} reload={reload} />
      <details className="mt-4 border-t border-line pt-3">
        <summary className="mb-3 cursor-pointer text-sm font-semibold">Advanced setup</summary>
        <Setup status={status} reload={reload} />
      </details>
    </Modal>}
  </>;
}
