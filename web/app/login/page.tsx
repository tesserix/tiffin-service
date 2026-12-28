"use client";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { Button, Card, ErrorNote, Field, inputCls } from "@/components/ui";
import { Logo } from "@/components/Logo";
import { resetAccount, useSession } from "@/components/session";
import { api, cognito } from "@/lib/api";

// Only plain same-site paths: no protocol-relative (//host), backslashes or control characters.
const safeNext = (n: string | null) => (n && /^\/(?![/\\])[A-Za-z0-9\-._~/?=&%]*$/.test(n) ? n : null);

const demos = [
  { label: "Customer: Asha", email: "asha@example.com", name: "Asha Kapoor", hint: "A regular customer" },
];

function LoginForm() {
  const { login } = useSession();
  const router = useRouter();
  const params = useSearchParams();
  const next = params.get("next");
  const [code, setCode] = useState(() => params.get("ref")?.trim().toUpperCase() ?? "");
  const referral = code.trim();
  const inviteField = (
    <Field label="Referral code (optional)" hint="New customers get 100 points once delivered food from one order exceeds A$30. Delivery fees don’t count.">
      <input className={inputCls} autoComplete="off" spellCheck={false} value={code} placeholder="MD-XXXX-XXXX"
        onChange={(e) => setCode(e.target.value.toUpperCase())} />
    </Field>
  );
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [switching, setSwitching] = useState(false);
  const switchAccount = async () => {
    setError(null);
    setSwitching(true);
    try {
      const { url } = await api<{ url: string }>(`/auth/switch?ref=${encodeURIComponent(referral)}`, { method: "POST" });
      resetAccount();
      window.location.assign(url);
    } catch {
      setSwitching(false);
      setError("Couldn’t switch accounts. Please try again.");
    }
  };
  const go = async (e: string, n: string) => {
    setError(null);
    try {
      const u = await login(e, n, referral);
      router.push(safeNext(next) ?? (u.is_admin ? "/admin" : u.is_chef ? "/admin/queue" : u.is_driver ? "/admin/deliveries" : "/"));
    } catch (err) {
      setError((err as Error).message);
    }
  };
  if (cognito) {
    const failure = params.get("error");
    return (
      <main className="grid min-h-svh place-items-center bg-gradient-to-br from-brand-soft via-cream to-orange-50 px-4 py-10">
        <section className="w-full max-w-md space-y-5 rounded-3xl border border-line bg-white p-6 shadow-xl shadow-brand/5 sm:p-9">
          <div className="mb-8 border-b border-line pb-5"><Logo /></div>
          <h1 className="text-2xl font-semibold">{failure === "access" || next === "/admin" ? "Mother’s Den kitchen sign-in" : next === "/checkout" ? "Sign in to place your order" : "Sign in to Mother’s Den"}</h1>
          {failure && <p role="alert" className="rounded-xl bg-red-50 p-3 text-sm text-chili">{failure === "referral" ? "Referral code not found. Re-enter the code or leave it blank to continue without a bonus." : failure === "access" ? "The selected Google account doesn’t have kitchen access. Choose an approved owner account." : "Google sign-in didn’t finish. Please try again."}</p>}
          {failure !== "access" && !next?.startsWith("/admin") && inviteField}
          {failure !== "access" && <a className="block rounded-xl bg-brand px-4 py-3.5 text-center font-semibold text-white hover:bg-brand-dark" href={`/api/v1/auth/google?next=${encodeURIComponent(safeNext(next) ?? "/")}&ref=${encodeURIComponent(referral)}`}>Continue with Google</a>}
          <Button className="w-full" variant={failure === "access" ? "primary" : "soft"} disabled={switching} onClick={switchAccount}>
            {switching ? "Opening Google…" : "Use a different Google account"}
          </Button>
          <p className="text-center text-xs leading-relaxed text-muted">Switching accounts clears your Fe3dr sign-in session in this browser.</p>
          <ErrorNote message={error} />
        </section>
      </main>
    );
  }
  return (
    <main className="mx-auto max-w-md px-4 py-12">
      <h1 className="text-2xl font-semibold tracking-tight">{next === "/checkout" ? "Sign in to place your order" : "Sign in"}</h1>
      <p className="mt-2 text-muted">Local test login. Any email works.</p>
      {inviteField}
      <Card className="mt-6 space-y-3">
        <p className="text-sm font-medium">Quick picks</p>
        {demos.map((d) => (
          <button key={d.email} onClick={() => go(d.email, d.name)} className="flex w-full items-center justify-between rounded-md border border-line px-4 py-3 text-left transition-colors hover:border-brand hover:bg-brand-soft/40">
            <span><span className="block font-medium">{d.label}</span><span className="text-xs text-muted">{d.hint}</span></span>
            <span className="text-xs text-muted">{d.email}</span>
          </button>
        ))}
      </Card>
      <form className="mt-4 space-y-3" onSubmit={(e) => { e.preventDefault(); void go(email, name); }}>
        <Field label="Or any email"><input className={inputCls} type="email" required value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" /></Field>
        <Field label="Name"><input className={inputCls} value={name} onChange={(e) => setName(e.target.value)} placeholder="Your name" /></Field>
        <ErrorNote message={error} />
        <Button type="submit" className="w-full">Continue</Button>
      </form>
    </main>
  );
}

export default function Login() {
  return <Suspense><LoginForm /></Suspense>;
}
