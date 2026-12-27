"use client";
import { createContext, useContext, useState, type ReactNode } from "react";
import { usePathname } from "next/navigation";
import { Button, Field, Modal, inputCls } from "./ui";

type Request = { title: string; message: string; action: string; reason?: boolean; danger?: boolean };
export type Decide = (request: Request) => Promise<string | null>;
const Context = createContext<Decide | null>(null);

export function useDecision() {
  const decide = useContext(Context);
  if (!decide) throw new Error("Missing DecisionProvider");
  return decide;
}

export function DecisionProvider({ children }: { children: ReactNode }) {
  const path = usePathname();
  const [dialog, setDialog] = useState<(Request & { resolve: (answer: string | null) => void; path: string }) | null>(null);
  const [note, setNote] = useState("");
  if (dialog && dialog.path !== path) setDialog(null);
  const decide: Decide = request => new Promise(resolve => {
    dialog?.resolve(null);
    setNote("");
    setDialog({ ...request, resolve, path });
  });
  function close(answer: string | null) {
    dialog?.resolve(answer);
    setDialog(null);
    setNote("");
  }
  return <Context.Provider value={decide}>
    {children}
    {dialog && <Modal open={dialog.path === path} title={dialog.title} onClose={() => close(null)}>
      <p className="mb-4 text-sm text-muted">{dialog.message}</p>
      {dialog.reason && <Field label="Reason"><textarea className={inputCls} maxLength={400} value={note} onChange={e => setNote(e.target.value)} /></Field>}
      <div className="mt-5 flex flex-wrap justify-end gap-2">
        <Button variant="ghost" onClick={() => close(null)}>Cancel</Button>
        <Button variant={dialog.danger ? "danger" : "primary"} disabled={dialog.reason && !note.trim()}
          onClick={() => close(dialog.reason ? note.trim() : "confirmed")}>{dialog.action}</Button>
      </div>
    </Modal>}
  </Context.Provider>;
}
