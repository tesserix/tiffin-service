"use client";
import { useEffect, useState } from "react";
import { Check, Copy, ExternalLink, RefreshCw, UserRound } from "lucide-react";
import { useSession } from "@/components/session";
import { useDecision } from "@/components/Decision";
import { Button, Card, Chip, ErrorNote, Field, inputCls, Modal } from "@/components/ui";
import { api } from "@/lib/api";
import { root, type Status } from "./workspace";

export const clients = { chatgpt: "ChatGPT", claude: "Claude" };
type Client = keyof typeof clients;
const server = "https://admin-mothersden.fe3dr.com/api/v1/marketing/mcp";
const providers = {
  chatgpt: {
    url: "https://chatgpt.com/plugins",
    create: "In Plugins, select Add → Add custom MCP server. Name it Mothers Den Marketing, paste the server URL, choose OAuth and create the plugin.",
    renew: "Open Mothers Den Marketing in ChatGPT and reconnect the account when prompted. If the plugin is missing, add it using the steps below.",
  },
  claude: {
    url: "https://claude.ai/plugins/yours?filter=connectors-only",
    create: "In Claude’s Connectors tab, select Add → Add custom connector. Name it Mothers Den Marketing, paste the server URL and select Connect.",
    renew: "Open Mothers Den Marketing in Claude’s Connectors settings and reconnect. If the connector is missing, add it using the steps below.",
  },
};

function Guide({ id, owner, renew, close }: { id: Client; owner: string; renew: boolean; close: () => void }) {
  const [copy, setCopy] = useState<"ready" | "copied" | "manual">("ready");
  const name = clients[id];
  const provider = providers[id];
  return <Modal open title={renew ? "Renew " + name : "Connect my " + name} onClose={close}>
    <div className="space-y-4 text-sm [overflow-wrap:anywhere]">
      <p>Use your own {name} account. You’re signed in to Mother’s Den as <strong>{owner}</strong>.</p>
      {renew && <p className="rounded-xl bg-cream p-3">{provider.renew} Approving again replaces your previous grant.</p>}
      <Field label="MCP server URL">
        <input className={inputCls} value={server} readOnly onFocus={e => e.target.select()} />
      </Field>
      <div className="flex flex-wrap gap-2">
        <Button variant="soft" onClick={async () => {
          try { await navigator.clipboard.writeText(server); setCopy("copied"); }
          catch { setCopy("manual"); }
        }}>{copy === "copied" ? <Check size={16} /> : <Copy size={16} />}
          <span role="status">{copy === "copied" ? "Copied" : "Copy URL"}</span>
        </Button>
        <a className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-brand px-4 font-semibold text-white hover:bg-brand-dark"
          href={provider.url} target="_blank" rel="noopener noreferrer">Open {name} <ExternalLink aria-hidden size={16} /></a>
      </div>
      {copy === "manual" && <p role="status">Select the URL above and copy it manually.</p>}
      <ol className="list-decimal space-y-2 pl-5">
        <li>{renew ? <details><summary className="cursor-pointer font-semibold">Need to add it again?</summary>{provider.create}</details> : provider.create}</li>
        <li>When Mother’s Den opens, check your owner account and select <strong>Allow briefs</strong>. Access lasts eight hours.</li>
        <li>Return here to check the connection. Try asking {name} to submit a WhatsApp dinner brief for owner review.</li>
      </ol>
      <p className="text-xs text-muted">Custom connectors depend on your plan and workspace permissions. If already installed, reconnect from {name} instead of creating a duplicate. Keep customer details out of briefs.</p>
      <Button className="w-full" variant="soft" onClick={close}>Check connection</Button>
    </div>
  </Modal>;
}

type Props = { connections: Record<string, string>; status: Status; reload: () => void };

export function Assistants({ connections, status, reload }: Props) {
  const { user } = useSession();
  const owner = user?.email || user?.name || "current owner";
  const decide = useDecision();
  const [guide, setGuide] = useState<Client | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const update = () => setNow(Date.now());
    const focus = () => { update(); reload(); };
    const timer = window.setInterval(update, 30000);
    window.addEventListener("focus", focus);
    return () => { clearInterval(timer); window.removeEventListener("focus", focus); };
  }, [reload]);

  async function disconnect(id: Client) {
    if (!await decide({ title: "Disconnect " + clients[id] + "?", action: "Disconnect", danger: true,
      message: "This stops new briefs from " + clients[id] + " for " + owner + ". Existing campaigns and other owners’ connections stay in place." })) return;
    setBusy(true);
    setError("");
    try {
      await api(root + "/disconnect", { body: { client_id: id } });
      reload();
    } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }

  return <Card className="space-y-3 text-sm [overflow-wrap:anywhere]">
    <div className="flex items-center gap-2">
      <UserRound size={17} className="text-brand" />
      <h2 className="flex-1 font-semibold">My assistants</h2>
      <Button size="sm" variant="ghost" aria-label="Refresh assistant connections" onClick={reload}><RefreshCw size={15} /></Button>
    </div>
    <p className="text-xs text-muted">{owner}</p>
    <p>Each owner connects separately. Assistants can submit briefs and finished drafts. Ask for the caption and photo first, then submit for review. Attach the photo privately in Admin if needed. They can’t read campaigns, approve or publish.</p>
    {(Object.keys(clients) as Client[]).map(id => {
      const name = clients[id];
      const expiry = Date.parse(connections[id]);
      const active = expiry > now;
      const soon = active && expiry - now <= 3600000;
      return <div key={id} className="space-y-2 border-t border-line pt-3">
        <div className="flex flex-wrap items-center justify-between gap-1">
          <strong>{name}</strong>
          <Chip tone={soon ? "warn" : active ? "good" : "neutral"}>
            {soon ? "Expires soon" : active ? "Connected" : !status[id] ? "Setup needed" : "Not connected"}
          </Chip>
        </div>
        {active && <p className="text-xs text-muted">Expires <time dateTime={connections[id]}>
          {new Date(expiry).toLocaleString(undefined, { day: "numeric", month: "short", hour: "numeric", minute: "2-digit", timeZoneName: "short" })}
        </time></p>}
        {status[id] ? <Button className="w-full" variant={active && !soon ? "ghost" : "soft"}
          disabled={busy} onClick={() => setGuide(id)}>{active ? "Renew " : "Connect my "}{name}</Button> :
          <p className="text-xs text-muted">Register the {name} callback in Manage connections → Advanced setup.</p>}
        {active && <Button className="w-full" variant="ghost" size="sm" disabled={busy} onClick={() => disconnect(id)}>Disconnect {name}</Button>}
      </div>;
    })}
    <ErrorNote message={error} />
    {guide && <Guide id={guide} owner={owner} renew={Date.parse(connections[guide]) > now}
      close={() => { setGuide(null); reload(); }} />}
  </Card>;
}
