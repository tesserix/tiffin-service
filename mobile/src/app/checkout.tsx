import { notesRemaining } from "@/lib/kitchen";
import { availableItem, parseItem, mealPrice } from "@/lib/portal";
import { router } from "expo-router";
import { useEffect, useMemo, useRef, useState } from "react";
import { Linking, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { Button, Empty, ErrorState, Loading, Stepper } from "@/components/ui";
import { api, API_URL } from "@/lib/api";
import { useCart } from "@/lib/cart";
import { longDay, money, policyText } from "@/lib/format";
import { useSession } from "@/lib/session";
import { color, font, radius } from "@/lib/theme";
import type { MenuDay, Quote } from "@/lib/types";

export default function Checkout() {
  const { user, address, config, ready } = useSession();
  const { cart, setQty, clear } = useCart();
  const [refresh, setRefresh] = useState(0);
  const [days, setDays] = useState<MenuDay[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const lines = useMemo(() => Object.entries(cart).sort(([a], [b]) => a.localeCompare(b)).map(([date, items]) => ({ date, lines: Object.entries(items).map(([key, qty]) => ({ ...parseItem(key), qty })) })), [cart]);
  const byDate = new Map(days?.map((d) => [d.date, d] as const));
  const unavailable = lines.some(({ date, lines: meals }) =>
    meals.some((l) => !availableItem(byDate.get(date), l.item_id, l.size)));
  const [dietary, setDietary] = useState("");
  const [spice, setSpice] = useState("");
  const [requests, setRequests] = useState("");
  const extras = config?.allow_kitchen_notes === true;
  const remaining = extras ? notesRemaining(dietary.trim(), spice, requests.trim()) : 500;
  const [cash, setCash] = useState(false);
  const method = config?.payid_enabled && !cash ? "payid" : "cod";
  const body = useMemo(() => ({ payment_method: method, days: lines }), [lines, method]);
  const profileReady = !!user && user.phone !== "" && user.has_address;
  const request = useMemo(() => ({ body, address, userId: user?.id }), [body, address, user?.id]);
  const [priced, setPriced] = useState<{ request: typeof request; quote: Quote } | null>(null);
  const quote = !unavailable && priced?.request === request ? priced.quote : null;

  useEffect(() => {
    api<{ days: MenuDay[] }>("/menu").then((r) => setDays(r.days)).catch((e: Error) => setError(e.message));
  }, [refresh]);
  useEffect(() => {
    if (!profileReady || unavailable || lines.length === 0) return;
    let current = true;
    api<Quote>("/orders/quote", { body: request.body })
      .then((quote) => { if (current) { setPriced({ request, quote }); setError(null); } })
      .catch((e: Error) => { if (current) { setPriced(null); setError(e.message); } });
    return () => { current = false; };
  }, [request, profileReady, unavailable, lines.length]);

  const attempt = useRef({ basket: "", id: "" });
  const place = async () => {
    if (!user || !profileReady || !quote || remaining < 0 || busy) return;
    setBusy(true);
    setError(null);
    try {
      const order = { ...body, spice_level: spice, expected_delivery_cents: quote.days[0].delivery_fee_cents, ...(extras ? { dietary: dietary.trim(), kitchen_notes: requests.trim() } : {}) };
      const basket = JSON.stringify([user?.id, order]);
      if (attempt.current.basket !== basket) {
        attempt.current = { basket, id: Date.now().toString(36) + "-" + Math.random().toString(36).slice(2) };
      }
      await api("/orders", { body: { ...order, request_id: attempt.current.id } });
      clear();
      router.replace("/orders");
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  };

  if (!days && error) return <SafeAreaView style={{flex: 1}}><ErrorState message={error} onRetry={() => { setError(null); setRefresh(n => n + 1); }} /></SafeAreaView>;
  if (!ready || !days) return <SafeAreaView style={{ flex: 1 }}><Loading /></SafeAreaView>;
  if (lines.length === 0) return <SafeAreaView style={{ flex: 1 }}><Empty title="Your cart is empty" body="Choose a few days from the menu." action={<Button label="Browse the menu" onPress={() => router.back()} />} /></SafeAreaView>;


  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: color.white }}>
      <ScrollView contentContainerStyle={{ padding: 20, paddingBottom: 40 }}>
        <View style={s.head}><Text style={s.title}>Checkout</Text><Button label="Close" variant="ghost" onPress={() => router.back()} /></View>
        {lines.map(({ date, lines: ls }) => (
          <View key={date} style={s.card}>
            <Text style={s.day}>{longDay(date)}</Text>
            {ls.map((l) => {
              const it = availableItem(byDate.get(date), l.item_id, l.size);
              const key = l.size ? l.item_id + "@" + l.size : l.item_id;
              if (!it) {
                const name = byDate.get(date)?.items.find((i) => i.id === l.item_id)?.name ?? "Unavailable item";
                return <View key={key} style={s.row}>
                  <Text style={{ flex: 1, color: color.danger }}>{name}{l.size ? " · " + l.size : ""} is no longer available.</Text>
                  <Button label={`Remove (${l.qty})`} variant="ghost" onPress={() => setQty(date, key, 0)} />
                </View>;
              }
              const portion = it.sizes?.find(option => option.size === l.size)?.portion ?? it.portion;
              return (
                <View key={key} style={s.row}>
                  <View style={{ flex: 1 }}><Text style={{ fontSize: 16 }}>{it.name}{l.size && " · " + l.size}</Text>{!!portion && <Text>{portion} per serving</Text>}<Text style={{ color: color.muted }}>{l.qty + " × " + money(mealPrice(it, l.size)) + " · " + money(l.qty * mealPrice(it, l.size))}</Text></View>
                  <Stepper qty={l.qty} label={it.name} onChange={(n) => setQty(date, key, n)} />
                </View>
              );
            })}
          </View>
        ))}

        {!user ? (
          <View style={s.card}>
            <Text style={s.day}>Sign in to place your order</Text>
            <Text style={{ color: color.muted, marginVertical: 8 }}>Ordering needs an account with your phone and delivery address, so we can deliver and keep you updated.</Text>
            <Button label="Sign in to continue" onPress={() => router.replace("/account")} />
          </View>
        ) : !profileReady ? (
          <View style={s.card}>
            <Text style={s.day}>Add your delivery details</Text>
            <Text style={{ color: color.muted, marginVertical: 8 }}>We need your mobile and address before you can order.</Text>
            <Button label="Add details" onPress={() => router.replace("/account")} />
          </View>
        ) : quote && (
          <View style={s.card}>
            <Text>Our home-cooked meals may contain gluten and other allergens. Please do not order if you have food allergies or dietary restrictions.</Text>
            {extras && <>
            <Text>Allergies or dietary requirements</Text>
            <TextInput style={s.input} accessibilityLabel="Allergies or dietary requirements" multiline maxLength={500} value={dietary} onChangeText={setDietary} />
            </>}
            <Text style={s.day}>Spice level</Text>
            <View style={{ flexDirection: "row", flexWrap: "wrap" }}>
              {["", "mild", "medium", "hot"].map(level => (
                <Pressable key={level} accessibilityRole="radio" accessibilityState={{ checked: spice === level }} onPress={() => setSpice(level)} style={{ padding: 12 }}>
                  <Text>{spice === level ? "● " : "○ "}{level || "Kitchen default"}</Text>
                </Pressable>
              ))}
            </View>
            {extras && <>
            <Text>Special requests</Text>
            <TextInput style={s.input} accessibilityLabel="Special requests" multiline maxLength={500} value={requests} onChangeText={setRequests} />
            <Text style={remaining < 0 ? s.error : s.policy}>{remaining < 0 ? `Shorten kitchen notes by ${-remaining} characters to place your order.` : `${remaining} characters remaining`}</Text>
            </>}
            <Text style={s.day}>Summary</Text>
            {quote.days.map((d) => <View key={d.date} style={s.row}><Text style={{ color: color.muted }}>{longDay(d.date)}</Text><Text>{money(d.items_cents)}</Text></View>)}
            <View style={s.row}><Text style={{ color: color.muted }}>Delivery ({quote.distance_km.toFixed(1)} km × {quote.days.length})</Text><Text>{money(quote.days.reduce((t, d) => t + d.delivery_fee_cents, 0))}</Text></View>
            {quote.owed_cents > 0 && <View style={s.row}><Text style={{ color: color.muted }}>Earlier cancellation fees</Text><Text>{money(quote.owed_cents)}</Text></View>}
            <View style={[s.row, { borderTopWidth: 1, borderTopColor: color.line, paddingTop: 10, marginTop: 6 }]}><Text style={{ fontSize: 18, fontWeight: font.bold }}>Total</Text><Text style={{ fontSize: 18, fontWeight: font.bold }}>{money(quote.total_cents)}</Text></View>
            <Text style={s.day}>Payment method</Text>
            {config?.payid_enabled && <View style={s.row}>
              {["PayID", "Cash"].map(label => {
                const selected = (label === "Cash") === cash;
                return <Pressable key={label} accessibilityRole="radio" accessibilityState={{ checked: selected }} onPress={() => setCash(label === "Cash")} style={{ padding: 12 }}>
                  <Text>{selected ? "●" : "○"} {label}</Text>
                </Pressable>;
              })}
            </View>}
            <Text style={s.note}>{method === "payid" ? "Pay after ordering. Use the reference for each day in Orders. Share your screenshot on the website." : "Pay the driver in cash."}</Text>
            <Pressable accessibilityRole="link" onPress={() => void Linking.openURL(API_URL + "/policies")}><Text style={s.policy}>By ordering you agree to our ordering terms. Read our privacy notice and terms.</Text></Pressable>
            <Button label={busy ? "Placing order…" : `Place order · ${money(quote.total_cents)}`} disabled={busy || remaining < 0} onPress={place} />
          </View>
        )}
        {error && <Text style={s.error} accessibilityRole="alert">{error}</Text>}
        {config && <Text style={s.policy}>{policyText(config)}</Text>}
      </ScrollView>
    </SafeAreaView>
  );
}

const s = StyleSheet.create({
  input: { borderWidth: 1, borderColor: color.line, borderRadius: radius.sm, padding: 10, minHeight: 48 },
  head: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", marginBottom: 12 },
  title: { fontSize: 28, fontWeight: font.heavy },
  card: { borderWidth: 1, borderColor: color.line, borderRadius: radius.md, padding: 16, marginBottom: 14, gap: 6 },
  day: { fontSize: 17, fontWeight: font.bold },
  row: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: 10, paddingVertical: 4 },
  note: { backgroundColor: color.surface, padding: 10, borderRadius: radius.sm, color: color.muted, marginVertical: 8 },
  error: { color: color.danger, backgroundColor: "#fdeceb", padding: 12, borderRadius: radius.sm, marginBottom: 12 },
  policy: { color: color.muted, fontSize: 12, lineHeight: 17 },
});
