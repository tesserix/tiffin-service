import { Redirect, useFocusEffect } from "expo-router";
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, AppState, FlatList, StyleSheet, Text, TextInput, View } from "react-native";
import { Button, Chip, Empty, ErrorState, Loading, Screen, statusTone } from "@/components/ui";
import { api } from "@/lib/api";
import { addDays, longDay, money, statusLabel } from "@/lib/format";
import { staffAreas, workActions } from "@/lib/portal";
import { useSession } from "@/lib/session";
import { color, font, radius } from "@/lib/theme";
import type { Card, DayContact, User } from "@/lib/types";

type Job = Omit<Card, "lines"> & {
  order_id: string; payment_reference: string; dietary?: string;
  lines: { id: string; name: string; qty: number }[] | null;
  history?: { line?: string; action: string; actor: string; chef?: string }[];
};

function QueueFrame({children}: {children: React.ReactNode}) {
  return <View style={{flex:1}}>{children}</View>;
}

export default function Work() {
  return <WorkQueue />;
}

export function WorkQueue({ initial }: { initial?: "Kitchen" | "Deliveries" }) {
  const { user, config, ready } = useSession();
  const [selection, setSelection] = useState<"Kitchen" | "Deliveries" | undefined>(initial);
  const [date, setDate] = useState<string>();
  if (!ready) return <Screen><Loading /></Screen>;
  const areas = staffAreas(user);
  if (!user || !areas.length) return <Redirect href="/account" />;
  const area = selection && areas.includes(selection) ? selection : areas[0];
  const day = date ?? config?.today;
  if (!day) return <Screen><Empty title="Schedule unavailable" body="Check your connection and reopen the app." /></Screen>;
  const Frame = initial ? QueueFrame : Screen;
  return <Frame>
    <View style={s.head}>
      <View style={s.row}>{!initial && areas.map(title => <Button key={title} label={title} variant={title === area ? "primary" : "ghost"} onPress={() => setSelection(title)} />)}</View>
      <View style={s.row}>
        <Button label="‹" variant="ghost" onPress={() => setDate(addDays(day, -1))} />
        <Text style={{flex: 1, textAlign: "center", fontWeight: font.bold}}>{longDay(day)}</Text>
        <Button label="›" variant="ghost" onPress={() => setDate(addDays(day, 1))} />
      </View>
    </View>
    <Jobs key={user.id + area + day} user={user} day={day} kitchen={area === "Kitchen"} />
  </Frame>;
}

function Jobs({user, day, kitchen}: {user: User; day: string; kitchen: boolean}) {
  const [jobs, setJobs] = useState<Job[]>();
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [busy, setBusy] = useState(false);
  const [contact, setContact] = useState<{id: string; detail: DayContact}>();
  const version = useRef(0);
  const lock = useRef(false);
  const active = useRef(false);
  const load = useCallback(async () => {
    const request = ++version.current;
    try {
      const rows = kitchen
        ? (await api<{cards: Job[]}>("/admin/queue?date=" + day)).cards
        : (await api<{stops: Job[]}>("/admin/deliveries?date=" + day)).stops;
      if (request !== version.current) return;
      setJobs((rows ?? []).filter(row => !["delivered", "cancelled"].includes(row.status)));
      setError("");
    } catch (e) {
      if (request === version.current) {
        setJobs(undefined);
        setContact(undefined);
        setError((e as Error).message);
      }
    }
  }, [day, kitchen]);
  useFocusEffect(useCallback(() => {
    const change = (state: string) => {
      active.current = state === "active";
      version.current++;
      setContact(undefined);
      setJobs(undefined);
      if (active.current) void load();
    };
    change(AppState.currentState ?? "inactive");
    const listener = AppState.addEventListener("change", change);
    const timer = setInterval(() => { if (active.current && !lock.current) void load(); }, 15000);
    return () => { listener.remove(); clearInterval(timer); change("inactive"); };
  }, [load]));
  useEffect(() => {
    if (!contact) return;
    const timer = setTimeout(() => setContact(undefined), 60000);
    return () => clearTimeout(timer);
  }, [contact]);

  async function act(job: Job, action: string, line?: string) {
    if (lock.current || !active.current) return;
    lock.current = true;
    setBusy(true);
    setContact(undefined);
    const request = ++version.current;
    const url = "/admin/queue/" + job.id;
    try {
      if (action === "contact") {
        const detail = await api<DayContact>(url + "/contact", {body: {}});
        if (request === version.current) setContact({id: job.id, detail});
      } else {
        if (line) await api(url + "/work", {body: {line, action}});
        else await api(url + "/status", {body: {status: action, payid_received: action === "delivered" && job.payment_method === "payid"}});
        if (active.current) await load();
      }
    } catch {
      if (active.current) {
        Alert.alert("Check the latest order", "The action could not be confirmed. Check its current status before trying again.");
        await load();
      }
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }

  if (error) return <ErrorState message={error} onRetry={load} />;
  if (!jobs) return <Loading />;
  const filtered = jobs.filter(j => [j.customer_name, j.area, j.order_id, j.dietary, ...(j.lines ?? []).map(l => l.name)].join(" ").toLowerCase().includes(query.toLowerCase().trim()));
  return <>
    <TextInput accessibilityLabel="Search orders" placeholder="Order, dish or suburb" style={s.search} value={query} onChangeText={setQuery} />
    <FlatList data={filtered} keyExtractor={job => job.id} refreshing={false} onRefresh={load}
      ListEmptyComponent={<Empty title={query ? "No matches" : "All caught up"} body="Pull down to refresh or choose another day." />}
      renderItem={({item: job}) => {
        const assigned = job.history?.find(e => e.action === "out_for_delivery")?.actor === user.id;
        const canDeliver = !kitchen && job.status === "out_for_delivery" && (assigned || user.is_admin);
        const lines = job.lines ?? [];
        const mine = lines.some(l => {
          const event = job.history?.find(e => e.line === l.id);
          return event?.action === "claim" && event.actor === user.id;
        });
        const detail = contact?.id === job.id ? contact.detail : undefined;
        return <View style={s.card}>
          <View style={s.row}><Text style={s.title}>#{job.order_id.slice(0,8).toUpperCase()}</Text><Chip tone={statusTone(job.status)} label={statusLabel[job.status] ?? job.status} /></View>
          <Text>{job.customer_name} · {job.area}</Text>
          {!!job.dietary && <Text style={s.warning}>{job.dietary}</Text>}
          {lines.map(line => {
            const last = job.history?.find(e => e.line === line.id);
            return <View key={line.id} style={s.row}>
              <Text style={s.title}>{line.qty} × {line.name}</Text>
              {kitchen && last?.action === "finish" && <Chip label="Done" tone="good" />}
              {kitchen && last?.action === "claim" && <Chip label={last.chef || "Claimed"} />}
              {kitchen && workActions(job.status, last, user.id).map(action =>
                <Button key={action} disabled={busy} label={action === "claim" ? "Claim item" : action === "finish" ? "Finish" : "Release"}
                  variant={action === "release" ? "ghost" : "primary"} onPress={() => act(job, action, line.id)} />)}
            </View>;
          })}
          {kitchen && job.status === "placed" && <Button disabled={busy} label="Accept order" onPress={() => act(job, "accepted")} />}
          {!kitchen && job.status === "ready" && <Button disabled={busy} label="Pick up delivery" onPress={() => act(job, "out_for_delivery")} />}
          {(canDeliver || kitchen && (mine || user.is_admin)) && (detail ? <>
            <Text selectable>{detail.address} {detail.instructions} {detail.phone}</Text>
            <Button label="Hide details" variant="ghost" onPress={() => setContact(undefined)} />
          </> : <Button disabled={busy} label="Show delivery details" variant="ghost" onPress={() => act(job, "contact")} />)}
          {canDeliver && <Button disabled={busy} label="Mark delivered" onPress={() => Alert.alert("Confirm delivery",
            job.collect_cents ? "Confirm receipt of " + money(job.collect_cents) + (job.payment_method === "payid" ? " via PayID · " + job.payment_reference : " in cash") : "Confirm handover to the customer.",
            [{text: "Cancel", style: "cancel"}, {text: "Delivered", onPress: () => act(job, "delivered")}])} />}
        </View>;
      }} />
  </>;
}

const s = StyleSheet.create({
  head: { padding: 16, gap: 10 },
  row: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", gap: 8 },
  title: { fontWeight: font.bold, fontSize: 16, color: color.ink },
  card: { margin: 14, marginTop: 0, borderWidth: 1, borderColor: color.line, borderRadius: radius.lg, padding: 16, gap: 14 },
  warning: { backgroundColor: "#fff0ce", padding: 12, borderRadius: radius.md, color: "#704200" },
  search: { marginHorizontal: 16, marginBottom: 16, backgroundColor: color.surface, minHeight: 48, paddingHorizontal: 16, borderRadius: radius.md },
});
