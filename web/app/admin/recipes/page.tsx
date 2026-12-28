"use client";

import { useSearchParams } from "next/navigation";
import { Suspense, useState, type FormEvent } from "react";
import { Select } from "@/components/Select";
import { useSession } from "@/components/session";
import { Button, Card, ErrorNote, Field, Loading, Modal, inputCls } from "@/components/ui";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";

type Recipe = {
  item_id: string;
  name: string;
  revision: number;
  servings: number;
  ingredients: string;
  steps: string;
  notes: string;
};

function RecipeEditor({ recipe, close, saved }: { recipe: Recipe; close: () => void; saved: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [dirty, setDirty] = useState(false);
  const [confirmClose, setConfirmClose] = useState(false);
  const requestClose = () => {
    if (busy) return;
    if (dirty) setConfirmClose(true);
    else close();
  };

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy) return;
    const form = new FormData(event.currentTarget);
    const body = {
      servings: Number(form.get("servings")),
      ingredients: String(form.get("ingredients")).trim(),
      steps: String(form.get("steps")).trim(),
      notes: String(form.get("notes")).trim(),
      revision: recipe.revision,
    };
    if (!body.ingredients || !body.steps) return setError("Add ingredients and cooking instructions.");
    setBusy(true);
    setError(null);
    try {
      await api(`/admin/recipes/${recipe.item_id}`, { method: "PUT", body });
      saved();
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  };

  return (
    <Modal open title={recipe.name} onClose={requestClose}>
      <form onSubmit={save} onChange={() => setDirty(true)}>
        <fieldset className="min-w-0 space-y-4" disabled={busy}>
          <Field label="Servings">
            <input className={inputCls} type="number" min={1} max={10000} required name="servings" defaultValue={recipe.servings || ""} />
          </Field>
          <Field label="Ingredients" hint="One per line. Include exact weights, volumes and spice quantities.">
            <textarea className={inputCls} name="ingredients" rows={5} maxLength={8000} required defaultValue={recipe.ingredients} placeholder="200 g red lentils" />
          </Field>
          <Field label="Method" hint="One step per line. Include timings, heat levels and how to check doneness.">
            <textarea className={inputCls} name="steps" rows={6} maxLength={16000} required defaultValue={recipe.steps} />
          </Field>
          <Field label="Kitchen notes (optional)">
            <textarea className={inputCls} name="notes" rows={3} maxLength={4000} defaultValue={recipe.notes} placeholder="Target taste, texture, allergens and portion size" />
          </Field>
          <ErrorNote message={error} />
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={requestClose}>Cancel</Button>
            <Button type="submit">{busy ? "Saving…" : "Save recipe"}</Button>
          </div>
        </fieldset>
      </form>
      <Modal open={confirmClose} title="Discard recipe changes?" onClose={() => setConfirmClose(false)}>
        <p className="text-muted">Your edits to {recipe.name} haven’t been saved.</p>
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={() => setConfirmClose(false)}>Keep editing</Button>
          <Button variant="danger" onClick={close}>Discard changes</Button>
        </div>
      </Modal>
    </Modal>
  );
}

export default function Recipes() {
  return <Suspense fallback={<Loading />}><RecipeBook /></Suspense>;
}

function RecipeBook() {
  const params = useSearchParams();
  const { user } = useSession();
  const { data, error, reload } = useLoad(() => api<{ recipes: Recipe[] }>("/admin/recipes"), "recipes");
  const selected = params.get("item");
  const [editing, setEditing] = useState<Recipe | null>(null);
  const [notice, setNotice] = useState("");
  if (!data && !error) return <Loading />;
  const all = data?.recipes ?? [];
  const list = user?.is_admin ? all : all.filter((r) => r.revision > 0);
  const recipe = selected ? list.find((r) => r.item_id === selected) : list[0];
  const lines = (text: string) => text.split("\n").map((line) => line.trim()).filter(Boolean);
  return (
    <div className="mx-auto max-w-4xl space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold">Recipes</h1>
          <p className="mt-1 text-muted">Choose a dish to see the kitchen’s shared recipe.</p>
        </div>
        <Button variant="ghost" onClick={() => { setNotice(""); reload(); }}>Refresh</Button>
      </div>
      <ErrorNote message={error} />
      {notice && <p role="status">{notice}</p>}
      {data && !list.length && <Card>{user?.is_admin ? "Add an item in Items & thalis to write its recipe." : "No recipes saved yet."}</Card>}
      {!!list.length && <Select label="Find a dish" placeholder="Choose a dish" value={recipe?.item_id ?? ""} onChange={(id) => {
          setNotice("");
          window.history.replaceState(null, "", "?item=" + encodeURIComponent(id));
        }}
          options={list.map((r) => ({ value: r.item_id, label: r.name, hint: r.revision ? "v" + r.revision : "No recipe" }))} />}
      {!!list.length && !recipe && <Card>This dish is unavailable. Choose another dish above.</Card>}
      {recipe && <Card className="space-y-6 wrap-anywhere sm:p-7">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-xl font-semibold">{recipe.name}</h2>
              {!!recipe.revision && <p className="text-sm text-muted">Serves {recipe.servings} · Version {recipe.revision}</p>}
            </div>
            {user?.is_admin && <Button onClick={() => setEditing(recipe)}>{recipe.revision ? "Edit recipe" : "Create recipe"}</Button>}
          </div>
          {!recipe.revision ? <p className="text-muted">No recipe saved for this dish yet.</p> : <>
            <div className="grid gap-6 border-t border-line pt-5 sm:grid-cols-[2fr_3fr]">
              <section>
                <h3 className="mb-3 font-semibold">Ingredients</h3>
                <ul className="list-disc space-y-2 pl-5">{lines(recipe.ingredients).map((line, i) => <li key={i}>{line}</li>)}</ul>
              </section>
              <section>
                <h3 className="mb-3 font-semibold">Method</h3>
                <ol className="list-decimal space-y-4 pl-6 marker:font-semibold">{lines(recipe.steps).map((line, i) => <li key={i}>{line}</li>)}</ol>
              </section>
            </div>
            {recipe.notes && <section className="rounded-xl bg-cream p-4">
              <h3 className="mb-2 font-semibold">Kitchen notes</h3>
              <p className="whitespace-pre-wrap">{recipe.notes}</p>
            </section>}
          </>}
      </Card>}
      {editing && <RecipeEditor recipe={editing} close={() => setEditing(null)} saved={() => {
        setNotice("Recipe saved for " + editing.name + ".");
        setEditing(null);
        reload();
      }} />}
    </div>
  );
}
