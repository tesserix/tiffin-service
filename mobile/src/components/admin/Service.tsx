import { useState } from "react";
import { Text, View } from "react-native";
import { Button, Stepper } from "@/components/ui";
import { api } from "@/lib/api";
import { longDay, money } from "@/lib/format";
import { useSession } from "@/lib/session";
import type { CustomerRow, MenuDay } from "@/lib/types";
import { Choice, Data, Input, Save, styles as s, useAttempt } from "./shared";

export function Customers({manual}: {manual:boolean}) {
  const [query,setQuery] = useState("");
  const [customer,setCustomer] = useState<CustomerRow>();
  const [limit,setLimit] = useState(15);
  if (customer) return <>
    <Button label="Change customer" variant="ghost" onPress={() => setCustomer(undefined)} />
    <Text style={s.title}>{customer.name} · {customer.phone_masked}</Text>
    <Data<{days:MenuDay[]}> path="/menu">{({days}) =>
      <Order days={days.filter(d => d.open)} customer={customer} done={() => setCustomer(undefined)} />}
    </Data>
  </>;
  return <Data<{customers:CustomerRow[]}> path="/admin/customers">{({customers}) => {
    const rows = customers.filter(c => [c.name,c.phone_masked,c.email_masked].join(" ").toLowerCase().includes(query.trim().toLowerCase()));
    return <>
      <Input label="Search customers" value={query} onChangeText={setQuery} />
      {!rows.length && <Text>No matching customers.</Text>}
      {rows.slice(0,limit).map(c => <View key={c.id} style={s.card}>
        <Text style={s.title}>{c.name || "Customer"}</Text>
        <Text>{c.email_masked} · {c.phone_masked}</Text>
        {!manual && <><Text>{c.orders} orders · {money(c.spent_cents)} spent</Text>
          <Text>{money(c.owed_cents)} owing · {c.cancelled} cancelled</Text></>}
        <Button label={manual ? "Select customer" : "Add order"} onPress={() => setCustomer(c)} />
      </View>)}
      {limit < rows.length && <Button variant="ghost" label="Show more" onPress={() => setLimit(limit+15)} />}
    </>;
  }}</Data>;
}

function Order({days, customer, done}: {days:MenuDay[]; customer:CustomerRow; done:()=>void}) {
  const {config} = useSession();
  const [date,setDate] = useState("");
  const [qty,setQty] = useState<Record<string,number>>({});
  const [dietary,setDietary] = useState("");
  const [payid,setPayid] = useState(false);
  const attempt = useAttempt();
  const day = days.find(d => d.date === date);
  if (!day) return <>
    <Text style={s.note}>{days.length ? "Select a delivery date" : "No open delivery dates."}</Text>
    {days.map(d => <Button key={d.date} label={longDay(d.date)} variant="ghost" onPress={() => setDate(d.date)} />)}
  </>;
  const choices = day.items.flatMap(i => (i.sizes?.length ? i.sizes : [{size:"",price_cents:i.price_cents}])
    .map(z => ({id:i.id, key:i.id+"@"+z.size, size:z.size, name:i.name+" "+z.size, price:z.price_cents})));
  const selected = choices.filter(c => qty[c.key]>0);
  const lines = selected.map(c => ({item_id:c.id, size:c.size, qty:qty[c.key]}));
  const total = selected.reduce((sum,c) => sum + c.price*qty[c.key],0);
  const body = {payment_method:payid ? "payid" : "cod", dietary, days:[{date,lines}]};
  return <>
    <Button label={longDay(date) + " · Change"} variant="ghost" onPress={() => {setDate("");setQty({});}} />
    {choices.map(c => <View key={c.key} style={s.card}>
      <Text>{c.name} · {money(c.price)}</Text>
      <Stepper label={c.name} qty={qty[c.key] ?? 0} onChange={v => setQty({...qty,[c.key]:Math.max(0,v)})} />
    </View>)}
    <Input label="Dietary requirements" value={dietary} onChangeText={setDietary} />
    {config?.payid_enabled && <Choice label="Use PayID" checked={payid} toggle={() => setPayid(!payid)} />}
    <Save label="Place order" disabled={!lines.length} done={done}
      detail={[customer.name, date, ...selected.map(c => qty[c.key]+" × "+c.name), money(total)+" before delivery", payid ? "PayID" : "Cash on delivery"].join("\n")}
      run={() => api("/admin/customers/"+customer.id+"/orders", {body:{...body,request_id:attempt({customer:customer.id,body})}})} />
  </>;
}

type Thread = {thread_id:string; name:string; preview:string; state:string; ticket:number; agent:string; unread:number};
type Message = {seq:number; from:string; body:string};
export function Messages() {
  const [id,setId] = useState("");
  return <Data<{threads:Thread[]}> path="/admin/chat/threads?since=0&wait=0">{({threads},reload) => {
    const selected = threads.find(t => t.thread_id === id);
    return <>
      <Button label={selected ? "All conversations" : "Refresh inbox"} variant="ghost" onPress={() => {setId("");reload();}} />
      {!threads.length && <Text>No conversations.</Text>}
      {selected ? <Conversation thread={selected} reload={reload} /> : threads.map(t =>
        <View key={t.thread_id} style={s.card}>
          <Text style={s.title}>{t.name} · {t.state}</Text>
          <Text>{t.preview}</Text>
          <Button label={"Open · "+t.unread+" unread"} onPress={() => setId(t.thread_id)} />
        </View>)}
    </>;
  }}</Data>;
}

function Conversation({thread,reload}: {thread:Thread; reload:()=>void}) {
  const {user} = useSession();
  const [after,setAfter] = useState(0);
  const [body,setBody] = useState("");
  const attempt = useAttempt();
  const path = "/admin/chat/threads/"+thread.thread_id;
  const mine = thread.agent === user?.id && thread.state === "active";
  return <>
    <Text style={s.title}>{thread.name} · {thread.state}</Text>
    {thread.state === "waiting" && <Save label="Accept conversation" detail={thread.name} done={reload}
      run={() => api(path+"/accept",{body:{ticket:thread.ticket}})} />}
    <Data<{messages:Message[]}> path={path+"?after="+after+"&wait=0"}>{({messages},refresh) => <>
      {messages.map(m => <View key={m.seq} style={s.card}><Text style={s.note}>{m.from}</Text><Text>{m.body}</Text></View>)}
      {messages.length >= 100 && <Button label="Next messages" onPress={() => setAfter(messages[messages.length-1].seq)} />}
      <Button label="Refresh messages" variant="ghost" onPress={refresh} />
      {mine && <>
        <Input label="Reply" multiline value={body} onChangeText={setBody} />
        <Save label="Send reply" disabled={!body.trim()} detail={thread.name} done={() => {setBody("");reload();}}
          run={() => api(path+"/messages",{body:{body,client_msg_id:attempt({body})}})} />
        <Save label="End conversation" detail={thread.name} done={reload} run={() => api(path+"/end",{body:{ticket:thread.ticket}})} />
      </>}
    </>}</Data>
  </>;
}
