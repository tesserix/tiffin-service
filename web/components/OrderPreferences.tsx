"use client";
import { useState } from "react";
import { useSession } from "@/components/session";
import { Field, inputCls } from "@/components/ui";
import { notesRemaining } from "@/lib/kitchen";

export function useOrderPreferences() {
  const { config } = useSession();
  const extras = config?.allow_kitchen_notes === true;
  const [dietary, setDietary] = useState("");
  const [spice, setSpice] = useState("");
  const [requests, setRequests] = useState("");
  const remaining = extras ? notesRemaining(dietary.trim(), spice, requests.trim()) : 500;
  const fields = (
    <>
      <Field label="Spice level" hint="Optional · Applies to every meal">
        <select className={inputCls} value={spice} onChange={e => setSpice(e.target.value)}>
          <option value="">Kitchen default</option>
          <option value="mild">Mild</option>
          <option value="medium">Medium</option>
          <option value="hot">Hot</option>
        </select>
      </Field>
      {extras && <>
        <Field label="Allergies or dietary requirements">
          <textarea className={inputCls} maxLength={500} value={dietary} onChange={e => setDietary(e.target.value)} />
        </Field>
        <Field label="Special requests">
          <textarea className={inputCls} maxLength={500} value={requests} onChange={e => setRequests(e.target.value)} />
        </Field>
        <p className="text-sm text-muted" role="status">{remaining < 0 ? `Shorten kitchen notes by ${-remaining} characters.` : `${remaining} characters remaining`}</p>
      </>}
    </>
  );
  return {
    fields, invalid: remaining < 0,
    values: { spice_level: spice, ...(extras ? { dietary: dietary.trim(), kitchen_notes: requests.trim() } : {}) },
    reset: () => { setDietary(""); setSpice(""); setRequests(""); },
  };
}
