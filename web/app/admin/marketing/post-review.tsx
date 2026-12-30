"use client";
import { useState } from "react";
import { ArrowUp, Check, MessageSquareText } from "lucide-react";
import { Button, Card, ErrorNote, Field, inputCls } from "@/components/ui";
import { api } from "@/lib/api";
import { channels, root, type Status } from "./workspace";

const modelNames: Record<string, string> = {
  "bedrock-chat": "Bedrock · GPT OSS", "vertex-chat": "Vertex AI · Gemini",
  "mothersden-claude": "Anthropic · Claude via Bedrock", "mothersden-openai": "OpenAI via Bedrock",
};
const site = "https://mothersden.fe3dr.com/";
const length = (text: string) => Array.from(text).length;
const clean = (text: string) => text
  .replace(/(?:\p{Extended_Pictographic}|\p{Emoji_Modifier}|\p{Regional_Indicator}|[\u200d\ufe0f])/gu, "")
  .replace(/https?:\/\/\S+|#\S+/gi, "")
  .replace(/[ \t]+/g, " ").replace(/!+/g, ".").trim();

function suggest(text: string, limit: number) {
  const skip = /^(?:facebook|instagram|order online|follow us|with love|team mother|thank you|please share|as part of|view the menu|our neighbours|all you need to do|mother.s den\s*[–-])/i;
  const lines = clean(text).split(/\n+|(?<=[.?])\s+/).map(s => s.trim())
    .filter(s => s && !skip.test(s));
  const facts = lines.filter(s => /\d/.test(s));
  const phrases = lines.filter(s => !/\d/.test(s) && s.length > 6);
  const hook = phrases.find(s => /\b(meals?|lunch|dinner|thalis?|curry|homemade|home-style)\b/i.test(s)) ?? phrases[0];
  const end = "View the menu and order\n" + site;
  const selected = new Set<string>();
  for (const line of [...facts, hook, ...phrases]) {
    if (!line || selected.has(line) || selected.size >= 3) continue;
    if (length([...selected, line, end].join("\n") + "\n") <= limit) selected.add(line);
  }
  const body = [hook && selected.has(hook) ? hook : "", ...[...selected].filter(s => s !== hook)].filter(Boolean).join("\n");
  return body ? body + "\n\n" + end : "";
}

export function PostReview({ status, done }: { status: Status; done: () => void }) {
  const [model, setModel] = useState("");
  const [follow, setFollow] = useState("");
  const [turns, setTurns] = useState<{ question: string; answer: string }[]>([]);
  const selected = status.models?.includes(model) ? model : status.models?.[0];
  const [source, setSource] = useState("");
  const [copy, setCopy] = useState("");
  const [channel, setChannel] = useState<keyof typeof channels>("whatsapp");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [id, setId] = useState("");
  const [sent, setSent] = useState(false);
  const [held, setHeld] = useState(false);
  const numbers = (s: string) => clean(s).match(/\d+(?:[.:]\d+)?/g) ?? [];
  const included = new Set(numbers(copy));
  const missing = numbers(source).some(value => !included.has(value));

  function reset(value: string) {
    setFollow(""); setTurns([]); setSource(value); setCopy(""); setNote(""); setError(""); setSent(false); setHeld(false); setId("");
  }
  async function revise(limit: number, ai: boolean, refine = false) {
    if (busy || !source.trim()) return;
    setBusy("review"); setError("");
    const original = refine || limit < 240 ? copy : source;
    try {
      let result = suggest(original, limit);
      let review = "Quick edit · Check the meaning, dates and offer against your original.";
      let blocked = false;
      if (ai) {
        const instruction = "Rewrite the following post in warm Australian English. Keep supplied facts, dates and prices. No icons or hashtags. One order link. Maximum " + limit + " characters.\n";
        const response = await api<{ copy: string; review: string; held: boolean }>(root + "/draft", {
          body: { channel, model: selected, brief: instruction + (refine ? follow.trim() + "\n" : "") + original },
        });
        setTurns(prev => [...prev, { question: refine ? follow.trim() : source, answer: response.copy }]);
        setFollow("");
        result = response.copy;
        review = response.review;
        blocked = response.held;
      }
      if (!result) throw new Error("Add a shorter sentence about the meal or offer to review.");
      setCopy(result); setNote(review); setHeld(blocked);
    } catch (e) { setError((e as Error).message); } finally { setBusy(""); }
  }
  async function submit() {
    if (busy || held || !copy.trim()) return;
    setBusy("send"); setError("");
    try {
      const draftId = id || crypto.randomUUID();
      setId(draftId);
      await api(root, { body: { id: draftId, revision: 0, action: "save", brief: copy.trim().split("\n")[0].slice(0, 90), channel, copy: copy.trim(), review: note } });
      reset(""); setSent(true); done();
    } catch (e) { setError((e as Error).message); } finally { setBusy(""); }
  }
  return <Card className="min-w-0 space-y-4 sm:p-6">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h2 className="flex items-center gap-2 text-lg font-bold"><MessageSquareText size={20} className="text-brand" />Post review</h2>
      <div className="flex gap-1 rounded-xl bg-cream p-1">
        {(Object.keys(channels) as (keyof typeof channels)[]).map(c =>
          <Button key={c} size="sm" disabled={!!busy} variant={channel === c ? "soft" : "ghost"} aria-pressed={channel === c}
            onClick={() => { if (channel !== c) { setChannel(c); reset(source); } }}>{channels[c]}</Button>)}
      </div>
    </div>
    {sent && <p role="status" className="flex gap-2 text-sm"><Check size={18} />Sent to all owners. You and one other owner must approve.</p>}
    <fieldset disabled={!!busy} className="min-w-0 space-y-3">
      <Field label="Post to review" hint="Only the edited post and review notes go to the team. Leave out customer details.">
        <textarea aria-label="Post to review" rows={copy ? 3 : 5} className={inputCls} maxLength={3000} value={source}
          placeholder="Paste your announcement here. Keep the details that matter, like order dates and prices."
          onChange={e => reset(e.target.value)} />
      </Field>
      {status.agent && selected && <Field label="AI model" hint={status.draft_cents ? 'Each AI request reserves A$' + (status.draft_cents / 100).toFixed(2) + ' from the shared A$10 monthly limit.' : undefined}>
        <select className={inputCls} aria-label="AI model" value={selected} onChange={e => setModel(e.target.value)}>
          {status.models?.map(m => <option key={m} value={m}>{modelNames[m] ?? m}</option>)}
        </select>
      </Field>}
      <div className="flex flex-wrap items-center gap-2">
        <Button disabled={!source.trim() || !!busy} onClick={() => revise(240, false)}><ArrowUp size={16} />Review my post</Button>
        {status.agent && <Button variant="soft" disabled={!source.trim() || length(source) > 800 || !!busy} onClick={() => revise(240, true)}>AI rewrite</Button>}
        <span className="text-xs text-muted">{length(source)} characters · Quick edit is free</span>
      </div>
      {status.agent && length(source) > 800 && <p className="text-sm">Shorten the original to 800 characters for AI rewrite.</p>}
      {busy && <p role="status">{busy === "send" ? "Sending for review…" : "Reviewing your post…"}</p>}
      {turns.length > 0 && <details className="text-sm">
        <summary className="cursor-pointer font-semibold">Conversation ({turns.length})</summary>
        {turns.map((turn, index) => <div className="space-y-2 py-2 whitespace-pre-wrap [overflow-wrap:anywhere]" key={index}>
          <p className="ml-6 rounded-xl bg-cream p-3"><strong>You</strong> · {turn.question}</p>
          <p className="mr-6 p-3"><strong>Mother’s Den</strong> · {turn.answer}</p>
        </div>)}
      </details>}
      {note ? <div className="space-y-3 rounded-2xl bg-cream p-3 sm:p-5">
        <p className="text-sm [overflow-wrap:anywhere]" aria-live="polite">{note}</p>
        <Field label="Suggested post"><textarea aria-label="Suggested post" className={inputCls} rows={6} value={copy} onChange={e => { setCopy(e.target.value); setNote("Edited by the author. Verify details before sharing."); }} /></Field>
        <p className="text-sm">{length(copy)} / 240 characters · {channels[channel]}</p>
        {missing && <p role="alert" className="text-sm text-chili">Some numbers were left out. Check dates, prices and quantities before sending.</p>}
        {held && <p role="alert">Resolve the feedback and request another AI review before sending.</p>}
        {status.agent && <div className="space-y-2">
          <Field label="Follow-up" hint="The assistant receives your current draft and this instruction.">
            <textarea className={inputCls} aria-label="Follow-up" rows={2} maxLength={350} value={follow}
              placeholder="Make it warmer and keep both dates" onChange={e => setFollow(e.target.value)} />
          </Field>
          <Button variant="soft" disabled={!follow.trim() || !copy.trim() || length(copy + follow) > 800 || !!busy}
            onClick={() => revise(240, true, true)}>Refine with AI</Button>
        </div>}
        <div className="flex flex-wrap gap-2">
          <Button variant="soft" disabled={held || !copy.trim()} onClick={() => revise(160, false)}>Make shorter</Button>
          <Button variant="ghost" onClick={() => reset("")}>Start over</Button>
          <Button disabled={!!busy || held || !copy.trim() || length(copy) > 240} onClick={submit}>Send to owners</Button>
        </div>
      </div> : null}
      <ErrorNote message={error} />
    </fieldset>
  </Card>;
}
