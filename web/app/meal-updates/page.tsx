"use client";
import Link from "next/link";
import { useState } from "react";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { mealInterests, type Interest } from "@/lib/mealInterests";
import { useSession } from "@/components/session";
import { Button, Card, ErrorNote, Loading } from "@/components/ui";

const endpoint = "/me/meal-updates";

function Preferences({ email }: { email: string }) {
  const { data, error, reload } = useLoad(() => api<{ interest: Interest | "" }>(endpoint), "");
  const [choice, choose] = useState<Interest | "">("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState("");
  const [notice, setNotice] = useState("");
  async function save(remove: boolean) {
    setBusy(true);
    setFailure("");
    setNotice("");
    try {
      await api(endpoint, remove ? { method: "DELETE" } : { method: "PUT", body: { interest: choice, consent: true } });
      choose("");
      setNotice(remove ? "You’ve unsubscribed." : "Your email preference is saved.");
      reload();
    } catch (e) { setFailure((e as Error).message); } finally { setBusy(false); }
  }
  if (error) return <><ErrorNote message={error} /><Button onClick={reload}>Retry</Button></>;
  if (!data) return <Loading />;
  return <div className="space-y-4">
    <fieldset disabled={busy} className="space-y-2">
      <legend className="mb-2 font-semibold">What would you like to hear about?</legend>
      {Object.entries(mealInterests).map(([key, label]) => <label key={key} className="flex items-center gap-3 rounded-xl border border-line p-3 has-checked:bg-brand-soft">
        <input type="radio" name="interest" checked={(choice || data.interest) === key} onChange={() => choose(key as Interest)} />{label}
      </label>)}
    </fieldset>
    <p className="break-words text-sm text-muted">By subscribing, you agree to receive Mother’s Den menus and promotions by email at {email}. Change your choice or unsubscribe here anytime.</p>
    <Button disabled={busy || !choice || choice === data.interest} onClick={() => save(false)}>{data.interest ? "Update preference" : "Subscribe by email"}</Button>
    {data.interest && <Button className="ml-1" variant="ghost" disabled={busy} onClick={() => save(true)}>Unsubscribe</Button>}
    <p role="status">{notice}</p><ErrorNote message={failure} />
  </div>;
}

export default function MealUpdates() {
  const { user, ready } = useSession();
  return <main className="mx-auto max-w-lg px-4 py-10"><Card className="space-y-5 sm:p-7">
    <h1 className="text-2xl font-bold">Meal updates</h1>
    {!ready ? <Loading /> : user ? <Preferences email={user.email} key={user.id} /> :
      <><p>Get menu ideas for one, dinner for two, student meals or group lunches. You can sign up before placing an order.</p>
        <Link className="block text-brand underline" href="/login?next=/meal-updates">Sign in to choose email updates</Link></>}
  </Card></main>;
}
