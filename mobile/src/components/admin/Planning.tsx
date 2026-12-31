import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Photo } from "@/components/ui";
import { api } from "@/lib/api";
import { addDays, longDay, money } from "@/lib/format";
import { capacityUpdate, cents } from "@/lib/workspace";
import type { AvailabilityDay, Item, MenuDay } from "@/lib/types";
import { Choice, Data, Input, Save, styles as s } from "./shared";

export function Menu({today}: {today: string}) {
  const [offset, setOffset] = useState(0);
  const date = addDays(today, offset);
  return <>
    <View style={s.row}>
      <Button variant="ghost" label="Previous" disabled={!offset} onPress={() => setOffset(offset-1)} />
      <Button variant="ghost" label="Next day" disabled={offset >= 29} onPress={() => setOffset(offset+1)} />
    </View>
    <Text style={s.title}>{longDay(date)}</Text>
    <Data<{days: MenuDay[]}> path="/admin/menu">{({days}, reload) =>
      <Data<{items: Item[]}> path="/admin/items">{({items}) =>
        <MenuEditor key={date} date={date} items={items} initial={days.find(d => d.date === date)?.items ?? []} reload={reload} />}
      </Data>}
    </Data>
  </>;
}

function MenuEditor({date, items, initial, reload}: {date: string; items: Item[]; initial: Item[]; reload: () => void}) {
  const [ids, setIds] = useState(initial.map(i => i.id));
  return <View style={s.card}>
    <Text style={s.note}>{ids.length} dishes selected</Text>
    {items.filter(i => i.active || ids.includes(i.id)).map(i => <Choice key={i.id} label={i.name}
      checked={ids.includes(i.id)} toggle={() => setIds(ids.includes(i.id) ? ids.filter(id => id !== i.id) : [...ids,i.id])} />)}
    {!items.some(i => i.active) && <Text>No active dishes available.</Text>}
    <Save label={ids.length ? "Publish menu" : "Clear menu"} disabled={!ids.length && !initial.length}
      detail={longDay(date) + " · " + ids.length + " dishes"} done={reload}
      run={() => api("/admin/menu/" + date, {method: "PUT", body: {item_ids: ids}})} />
  </View>;
}

export function Capacity() {
  const [date, setDate] = useState("");
  return <Data<{days: AvailabilityDay[]}> path="/admin/availability">{({days}, reload) => <>
    {!days.length && <Text>No service days scheduled.</Text>}
    {days.map(day => date === day.date ? <Limit key={day.date} day={day} reload={reload} /> :
      <Button key={day.date} variant="ghost" label={longDay(day.date) + " · " + (day.closed ? "Closed" : day.booked + " booked")}
        onPress={() => setDate(day.date)} />)}
  </>}</Data>;
}

function Limit({day, reload}: {day: AvailabilityDay; reload: () => void}) {
  const [limit, setLimit] = useState(String(day.max_meals ?? ""));
  const [note, setNote] = useState(day.note);
  const [closed, setClosed] = useState(day.closed);
  return <View style={s.card}>
    <Text style={s.title}>{longDay(day.date)}</Text>
    <Text>{day.booked} booked</Text>
    <Choice label="Closed for orders" checked={closed} toggle={() => setClosed(!closed)} />
    <Input label="Meal limit (blank for default)" keyboardType="number-pad" value={limit} onChangeText={setLimit} />
    <Input label="Customer note" value={note} onChangeText={setNote} maxLength={200} />
    <Save label="Save capacity" detail={day.date + (closed ? " · Closed" : " · Limit " + (limit || "default"))}
      run={() => api("/admin/availability/" + day.date, {method:"PUT", body:capacityUpdate(limit,closed,note)})} done={reload} />
  </View>;
}

export function Dishes() {
  const [id, setId] = useState("");
  const [query, setQuery] = useState("");
  return <Data<{items: Item[]}> path="/admin/items">{({items}, reload) => <>
    <Input label="Find a dish" value={query} onChangeText={setQuery} />
    <Button label="New draft" onPress={() => setId("new")} />
    {id && <Dish key={id} item={items.find(i => i.id === id)} done={() => { setId(""); reload(); }} />}
    {items.filter(i => i.name.toLowerCase().includes(query.toLowerCase())).map(i =>
      <Button variant="ghost" key={i.id} label={i.name + " · " + (i.active ? money(i.price_cents) : "Draft")} onPress={() => setId(i.id)} />)}
  </>}</Data>;
}

function Dish({item, done}: {item?: Item; done: () => void}) {
  const [name, setName] = useState(item?.name ?? "");
  const [description, setDescription] = useState(item?.description ?? "");
  const [price, setPrice] = useState(item ? (item.price_cents/100).toFixed(2) : "");
  const [active, setActive] = useState(item?.active ?? false);
  return <View style={s.card}>
    {item?.photo_key ? <><Photo name={item.name} photoKey={item.photo_key} style={{height:150}} />
      <Choice label="Available for sale" checked={active} toggle={() => setActive(!active)} /></> :
      <Text style={s.note}>Draft only. Add a photo on the owner site before selling.</Text>}
    <Input label="Dish name" value={name} onChangeText={setName} />
    <Input label="Description" multiline value={description} onChangeText={setDescription} />
    <Input label="Base price ($)" keyboardType="decimal-pad" value={price} onChangeText={setPrice} />
    <Save label="Save dish" disabled={!name.trim()} detail={name + " · $" + price} done={done}
      run={() => api("/admin/items" + (item ? "/" + item.id : ""), {method:item ? "PUT" : "POST",
        body:{name:name.trim(), description, price_cents:cents(price), kind:item?.kind ?? "item", active}})} />
  </View>;
}

type Recipe = {item_id:string; name:string; servings:number; ingredients:string; steps:string; notes:string; revision:number};
export function Recipes({owner}: {owner:boolean}) {
  const [id, setId] = useState("");
  return <Data<{recipes:Recipe[]}> path="/admin/recipes">{({recipes},reload) => <>
    {!recipes.length && <Text>No recipes available yet.</Text>}
    {recipes.map(r => <View key={r.item_id}>
      <Button variant="ghost" label={r.name} onPress={() => setId(id === r.item_id ? "" : r.item_id)} />
      {id === r.item_id && <RecipeEditor recipe={r} owner={owner} reload={reload} />}
    </View>)}
  </>}</Data>;
}

function RecipeEditor({recipe, owner, reload}: {recipe:Recipe; owner:boolean; reload:()=>void}) {
  const [servings,setServings] = useState(String(recipe.servings));
  const [ingredients,setIngredients] = useState(recipe.ingredients);
  const [steps,setSteps] = useState(recipe.steps);
  const [notes,setNotes] = useState(recipe.notes);
  return <View style={s.card}>
    <Input editable={owner} label="Servings" keyboardType="number-pad" value={servings} onChangeText={setServings} />
    <Input editable={owner} multiline label="Ingredients" value={ingredients} onChangeText={setIngredients} />
    <Input editable={owner} multiline label="Method" value={steps} onChangeText={setSteps} />
    <Input editable={owner} multiline label="Notes" value={notes} onChangeText={setNotes} />
    {owner && <Save label="Save recipe" detail={recipe.name} done={reload} disabled={!ingredients.trim() || !steps.trim() || !(Number(servings)>0)}
      run={() => api("/admin/recipes/" + recipe.item_id, {method:"PUT", body:{servings:Number(servings),ingredients,steps,notes,revision:recipe.revision}})} />}
  </View>;
}

type Profile = {profile:string; measure:string; piece_unit:string; dishes:string[]; sizes:{size:string; pieces:number; amount:number|null; revision:number}[]};
export function Portions() {
  return <Data<{profiles:Profile[]}> path="/admin/portions">{({profiles},reload) => <>
    {!profiles.length && <Text>No portion profiles yet.</Text>}
    {profiles.map(p => <Sizes key={p.profile} profile={p} reload={reload} />)}
  </>}</Data>;
}

function Sizes({profile, reload}: {profile:Profile; reload:()=>void}) {
  const [sizes,setSizes] = useState(profile.sizes);
  return <View style={s.card}>
    <Text style={s.title}>{profile.profile.replaceAll("_"," ")}</Text>
    <Text>{profile.dishes?.join(", ")}</Text>
    {sizes.map((row,i) => <View key={row.size}>
      {(["pieces","amount"] as const).map(field => row[field] !== null && <Input key={field} keyboardType="number-pad"
        label={row.size + " · " + (field === "pieces" ? profile.piece_unit : profile.measure)} value={String(row[field] || "")}
        onChangeText={v => setSizes(sizes.map((r,j) => i === j ? {...r,[field]: Number(v)} : r))} />)}
    </View>)}
    <Save label="Save portions" detail={profile.profile} done={reload}
      run={() => api("/admin/portions/" + encodeURIComponent(profile.profile), {method:"PUT",body:{sizes}})} />
  </View>;
}
