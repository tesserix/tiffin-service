import { router, useFocusEffect } from "expo-router";
import { useCallback, useState } from "react";
import { AppState, Alert, FlatList, StyleSheet, Text, TextInput, View } from "react-native";
import { Button, Chip, Empty, ErrorState, Loading, Screen, statusTone } from "@/components/ui";
import { api } from "@/lib/api";
import { longDay, money, statusLabel } from "@/lib/format";
import { useSession } from "@/lib/session";
import { color, font, radius } from "@/lib/theme";
import type { Order, OrderDay } from "@/lib/types";

export default function Orders() {
  const { user, ready } = useSession();
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reasons, setReasons] = useState<Record<string, string>>({});
  const [refreshing, setRefreshing] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    try {
      setOrders((await api<{ orders: Order[] }>("/orders")).orders);
    } catch (e) {
      setError((e as Error).message);
    }
  }, []);
  useFocusEffect(useCallback(() => {
    if (!user) return;
    void load();
    const timer = setInterval(() => {
      if (AppState.currentState === "active") void load();
    }, 15000);
    const listener = AppState.addEventListener("change", state => {
      if (state === "active") void load();
    });
    return () => { clearInterval(timer); listener.remove(); };
  }, [user, load]));

  const cancel = (d: OrderDay) => {
    const reason = reasons[d.id]?.trim();
    if (!reason) return Alert.alert("Enter a cancellation reason");
    const fee = d.cancel_fee_now_cents;
    Alert.alert(
      `Cancel ${longDay(d.date)}?`,
      fee === 0 ? "This is free to cancel." : `Cancelling now costs ${money(fee)} (${Math.round((fee / d.total_cents) * 100)}% of ${money(d.total_cents)}).`,
      [
        { text: "Keep this day", style: "cancel" },
        { text: fee === 0 ? "Cancel day" : `Cancel and pay ${money(fee)}`, style: "destructive", onPress: async () => {
          try { await api(`/order-days/${d.id}/cancel`, { body: { reason } }); await load(); } catch (e) { Alert.alert("Couldn't cancel", (e as Error).message); }
        } },
      ],
    );
  };

  if (!ready) return <Screen><Loading /></Screen>;
  if (!user) return <Screen><Empty title="Your orders" body="Sign in to see and manage your orders." action={<Button label="Sign in" onPress={() => router.push("/account")} />} /></Screen>;
  if (error) return <Screen><ErrorState message={error} onRetry={load} /></Screen>;
  if (!orders) return <Screen><Loading /></Screen>;

  const rows = orders.flatMap((o) => o.days.map(day => ({ ...day, order: o })));
  return (
    <Screen>
      <FlatList
        data={rows}
        keyExtractor={(d) => d.id}
        refreshing={refreshing}
        onRefresh={async () => { setRefreshing(true); await load(); setRefreshing(false); }}
        contentContainerStyle={{ padding: 16, paddingBottom: 40, gap: 12 }}
        ListHeaderComponent={<Text style={s.title}>Orders</Text>}
        ListEmptyComponent={<Empty title="No orders yet" body="Pick a few days from the menu." action={<Button label="Browse the menu" onPress={() => router.push("/")} />} />}
        renderItem={({ item: d }) => (
          <View style={[s.card, d.status === "cancelled" && { opacity: 0.65 }]}>
            <Text style={{color: color.muted}}>Order #{d.order.id.slice(0, 8).toUpperCase()}</Text>
            <View style={s.row}><Text style={s.day}>{longDay(d.date)}</Text><Chip label={statusLabel[d.status] ?? d.status} tone={statusTone(d.status)} /></View>
            {d.lines.map((l) => <View key={l.item_id} style={s.row}><Text>{l.qty} × {l.name}</Text><Text style={{ color: color.muted }}>{money(l.qty * l.unit_price_cents)}</Text></View>)}
            <View style={[s.row, { marginTop: 4 }]}><Text style={{ color: color.muted }}>Delivery</Text><Text style={{ color: color.muted }}>{money(d.delivery_fee_cents)}</Text></View>
            <View style={[s.row, s.total]}><Text style={{ fontWeight: font.bold, fontSize: 16 }}>{money(d.total_cents)}</Text>
              {d.cancel_fee_cents > 0 && <Text style={{ color: color.danger }}>Cancellation fee {money(d.cancel_fee_cents)}</Text>}</View>
            {!!d.order.dietary && <Text>Kitchen notes · {d.order.dietary}</Text>}
            {d.status !== "cancelled" && (d.order.payment_method === "payid" ? (
              <View>
                <Text>{d.status === "delivered" ? "PayID received" : d.has_payid_proof ? "Receipt shared" : "PayID to transfer"} · {money(d.collect_cents)}</Text>
                {d.status !== "delivered" && <>
                  {d.order.payid?.endsWith(".test") && <Text style={{ color: color.danger }}>Test only. Do not send money.</Text>}
                  <Text selectable>{d.order.payid}</Text>
                  <Text>Verify the account name matches {d.order.payid_name} before paying.</Text>
                </>}
                <Text selectable>Reference · {d.payment_reference}</Text>
              </View>
            ) : <Text>{d.order.payment_method === "cod" ? "Cash on delivery" : "Card"}</Text>)}
            {d.cancel_reason && <Text>Cancelled by {d.cancelled_by === "admin" ? "the kitchen" : "you"} · {d.cancel_reason}</Text>}
            {d.can_cancel && <TextInput maxLength={400} accessibilityLabel="Cancellation reason" placeholder="Reason if cancelling this delivery"
              value={reasons[d.id] ?? ""} onChangeText={text => setReasons(old => ({ ...old, [d.id]: text }))} />}
            {d.can_cancel && <Button label="Cancel this day" variant="ghost" onPress={() => cancel(d)} style={{ marginTop: 10 }} />}
            {d.can_cancel && !d.can_modify && <Text style={s.hint}>Changes are locked inside 24 hours. Change these on the website.</Text>}
          </View>
        )}
      />
    </Screen>
  );
}

const s = StyleSheet.create({
  title: { fontSize: 28, fontWeight: font.heavy, marginBottom: 4 },
  card: { borderWidth: 1, borderColor: color.line, borderRadius: radius.md, padding: 16, gap: 4 },
  row: { flexDirection: "row", justifyContent: "space-between", alignItems: "center", gap: 8 },
  day: { fontSize: 17, fontWeight: font.bold, flex: 1 },
  total: { borderTopWidth: 1, borderTopColor: color.line, paddingTop: 8, marginTop: 6 },
  hint: { color: color.muted, fontSize: 12, marginTop: 8 },
});
