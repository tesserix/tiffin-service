import { useState } from "react";
import { Text, View } from "react-native";
import { Button } from "@/components/ui";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import { useSession } from "@/lib/session";
import { capacityUpdate, cents } from "@/lib/workspace";
import type { Settings } from "@/lib/types";
import { Choice, Data, Input, Save, styles as s, useAttempt } from "./shared";

type FinanceReport = {
  from:string; to:string; sales_cents:number; delivery_fee_cents:number; fees_owed_cents:number;
  cash_to_collect_cents:number; payid_to_collect_cents:number; points_liability_cents:number;
  per_day:{date:string; delivered:number; sales_cents:number}[];
};
export function Finance() {
  const [days,setDays] = useState(30);
  return <>
    <View style={s.row}>{[7,30,90].map(n => <Button label={n+" days"} key={n}
      variant={days === n ? "primary" : "ghost"} onPress={() => setDays(n)} />)}</View>
    <Data<FinanceReport> path={"/admin/finance?days="+days}>{r => <>
      <View style={s.card}>
        <Text>{r.from} – {r.to}</Text>
        <Text style={s.title}>{money(r.sales_cents)} sales</Text>
        <Text>Delivery fees · {money(r.delivery_fee_cents)}</Text>
        <Text>Cash to collect · {money(r.cash_to_collect_cents)}</Text>
        <Text>PayID to collect · {money(r.payid_to_collect_cents)}</Text>
        <Text>Fees owed · {money(r.fees_owed_cents)}</Text>
        <Text>Points liability · {money(r.points_liability_cents)}</Text>
      </View>
      {r.per_day?.map(d => <Text key={d.date}>{d.date} · {d.delivered} delivered · {money(d.sales_cents)}</Text>)}
    </>}</Data>
  </>;
}

type Ledger = {sales:number; costs:number; profit:number; stock:{label:string; unit:string; milli:number}[]};
export function Inventory({today}: {today:string}) {
  const [monthly,setMonthly] = useState(false);
  const period = monthly ? today.slice(0,7) : today;
  return <>
    <Choice label="Show this month" checked={monthly} toggle={() => setMonthly(!monthly)} />
    <Data<Ledger> path={"/admin/inventory?period="+period}>{(r,reload) => <>
      <View style={s.card}>
        <Text style={s.title}>{period} · {money(r.profit)} profit</Text>
        <Text>{money(r.sales)} sales · {money(r.costs)} expenses</Text>
        {r.stock?.map(i => <Text key={i.label}>{i.label} · {i.milli/1000} {i.unit}</Text>)}
      </View>
      <Entry day={today} done={reload} owner />
    </>}</Data>
  </>;
}

export function Entry({day,done,owner}: {day:string; done:()=>void; owner:boolean}) {
  const [kind,setKind] = useState("expense");
  const [unit,setUnit] = useState("kg");
  const [label,setLabel] = useState("");
  const [amount,setAmount] = useState("");
  const [qty,setQty] = useState("");
  const attempt = useAttempt();
  const paid = kind === "purchase" || kind === "expense";
  const stock = kind !== "expense";
  const {user} = useSession();
  return <View style={s.card}>
    <Text style={s.title}>New entry · {day}</Text>
    <View style={s.row}>{(owner ? ["expense","purchase","use","waste"] : ["expense","purchase"]).map(k =>
      <Button key={k} label={k} variant={k === kind ? "primary" : "ghost"} onPress={() => setKind(k)} />)}</View>
    <Input label="Item or expense" value={label} onChangeText={setLabel} />
    {paid && <Input label="Amount paid ($)" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />}
    {stock && <>
      <Input label="Quantity" value={qty} keyboardType="decimal-pad" onChangeText={setQty} />
      <View style={s.row}>{["kg","L","each"].map(u => <Button label={u} key={u} variant={unit === u ? "primary" : "ghost"} onPress={() => setUnit(u)} />)}</View>
    </>}
    <Save label={owner ? "Record entry" : "Submit for review"} disabled={!label.trim() || (stock && !(Number(qty)>0))}
      detail={[kind,label,paid ? "$"+amount : "",stock ? qty+" "+unit : ""].join(" ")} done={done} run={() => {
        const entry = {day,kind,label,unit:stock ? unit : "",milli:stock ? Math.round(Number(qty)*1000) : 0,
          cents:paid ? cents(amount) : 0,payer_id:owner && paid ? user?.id : undefined};
        return api(owner ? "/admin/inventory" : "/me/expenses",{body:{...entry,id:attempt(entry)}});
      }} />
  </View>;
}

type Access = {email:string; chef:boolean; driver:boolean; owner:boolean};
const blank = {email:"",chef:false,driver:false,owner:false};
export function Team() {
  const {user} = useSession();
  const [edit,setEdit] = useState<Access>();
  return <Data<{members:Access[]}> path="/admin/team">{({members},reload) => {
    const email = edit?.email.trim().toLowerCase();
    const exists = members.some(m => m.email.toLowerCase() === email);
    const remove = edit && !edit.owner && !edit.chef && !edit.driver;
    return edit ? <View style={s.card}>
      <Input label="Google email" autoCapitalize="none" keyboardType="email-address" value={edit.email}
        onChangeText={email => setEdit({...blank,email})} />
      {(["owner","chef","driver"] as const).map(k => <Choice key={k} label={k} checked={edit[k]} toggle={() => setEdit({...edit,[k]:!edit[k]})} />)}
      <Text style={s.note}>Owners can change team access, finances and all operations.</Text>
      <Save label={remove ? "Remove access" : "Save permissions"} disabled={!email?.includes("@") || email === user?.email || (!exists && remove)}
        detail={email+" · "+(["owner","chef","driver"] as const).filter(k => edit[k]).join(", ")}
        run={() => api("/admin/team",{method:"PUT",body:{...edit,email}})} done={() => {setEdit(undefined);reload();}} />
      <Button label="Cancel" variant="ghost" onPress={() => setEdit(undefined)} />
    </View> : <>
      <Button label="Add team member" onPress={() => setEdit(blank)} />
      {members.map(m => <View key={m.email} style={s.card}>
        <Text selectable>{m.email}</Text>
        <Text>{[m.owner && "Owner",m.chef && "Chef",m.driver && "Driver"].filter(Boolean).join(" · ")}</Text>
        {m.email !== user?.email && <Button variant="ghost" label="Edit roles" onPress={() => setEdit(m)} />}
      </View>)}
    </>;
  }}</Data>;
}

export function Preferences() {
  return <Data<Settings> path="/admin/settings">{(value,reload) => <SettingsForm value={value} reload={reload} />}</Data>;
}

function SettingsForm({value,reload}: {value:Settings; reload:()=>void}) {
  const [paused,setPaused] = useState(value.pause_orders);
  const [cap,setCap] = useState(String(value.max_meals_per_day));
  return <View style={s.card}>
    <Text style={s.title}>Ordering · {value.timezone}</Text>
    <Choice label="Pause all new orders" checked={paused} toggle={() => setPaused(!paused)} />
    <Input label="Daily meal limit (0 for unlimited)" value={cap} keyboardType="number-pad" onChangeText={setCap} />
    <Save label="Save ordering settings" disabled={!cap} done={reload}
      detail={(paused ? "Pause new orders" : "Accept new orders during service hours")+" · daily limit "+cap}
      run={() => api("/admin/settings",{method:"PUT",body:{...value,pause_orders:paused,max_meals_per_day:capacityUpdate(cap,false,"").max_meals}})} />
  </View>;
}
