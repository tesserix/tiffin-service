import { router } from "expo-router";
import { useCallback, useEffect, useMemo, useState } from "react";
import { FlatList, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { ErrorState, Loading, Photo, Screen, Stepper } from "@/components/ui";
import { api } from "@/lib/api";
import { useCart } from "@/lib/cart";
import { addDays, clock12, longDay, money, shortDay } from "@/lib/format";
import { useSession } from "@/lib/session";
import { color, font, radius, shadow } from "@/lib/theme";
import type { Item, MenuDay } from "@/lib/types";

const closedText: Record<string, string> = {
  paused: "The kitchen is not taking new orders right now.",
  closed_day: "The kitchen is closed on this day.",
  cutoff: "Ordering for this day has closed.",
  sold_out: "This day is fully booked.",
};

export default function MenuScreen() {
  const { config, user } = useSession();
  const { cart, meals, setQty, prune } = useCart();
  const [days, setDays] = useState<MenuDay[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);

  const load = useCallback(() => {
    setError(null);
    api<{ days: MenuDay[] }>("/menu")
      .then((r) => { setDays(r.days); prune(new Set(r.days.filter((d) => d.open).map((d) => d.date))); })
      .catch((e: Error) => setError(e.message));
  }, [prune]);
  useEffect(load, [load]);

  const byDate = useMemo(() => new Map((days ?? []).map((d) => [d.date, d])), [days]);
  const strip = useMemo(() => (config ? Array.from({ length: 14 }, (_, i) => addDays(config.today, i)) : []), [config]);
  const active = selected && byDate.has(selected) ? selected : (days?.find((d) => d.open) ?? days?.[0])?.date ?? null;
  const day = active ? byDate.get(active) : undefined;
  const items = useMemo(() => [...(day?.items ?? [])].sort((a, b) => (a.kind === b.kind ? 0 : a.kind === "thali" ? -1 : 1)), [day]);
  const itemsCents = Object.entries(cart).reduce((sum, [date, lines]) =>
    sum + Object.entries(lines).reduce((t, [id, q]) => t + q * (byDate.get(date)?.items.find((i) => i.id === id)?.price_cents ?? 0), 0), 0);

  const label = (d: string) => (config && d === config.today ? "Today" : config && d === addDays(config.today, 1) ? "Tomorrow" : shortDay(d));

  const renderItem = ({ item }: { item: Item }) => {
    const qty = day ? cart[day.date]?.[item.id] ?? 0 : 0;
    const closed = day && !day.open;
    return (
      <View style={s.cell}>
        <View>
          <Photo photoKey={item.photo_key} name={item.name} kind={item.kind} style={s.photo} />
          {item.kind === "thali" && <View style={s.tag}><Text style={s.tagText}>Thali</Text></View>}
          {!closed && day && !item.sizes?.length && (
            <View style={s.addWrap}>
              {qty === 0 ? (
                <Pressable accessibilityLabel={`Add ${item.name}`} onPress={() => setQty(day.date, item.id, 1)} style={({ pressed }) => [s.add, shadow, pressed && { opacity: 0.8 }]}>
                  <Text style={{ fontSize: 26, fontWeight: font.regular }}>+</Text>
                </Pressable>
              ) : (
                <View style={[{ backgroundColor: color.white, borderRadius: radius.pill }, shadow]}><Stepper qty={qty} label={item.name} onChange={(n) => setQty(day.date, item.id, n)} /></View>
              )}
            </View>
          )}
        </View>
        <Text style={s.name} numberOfLines={2}>{item.name}</Text>
        <Text style={s.price}>{money(item.price_cents)}</Text>
        <Text style={s.desc} numberOfLines={2}>{item.description}</Text>
      </View>
    );
  };

  return (
    <Screen>
      {error ? <ErrorState message={error} onRetry={load} /> : !days ? <Loading /> : (
        <>
          <FlatList
            data={items}
            keyExtractor={(i) => i.id}
            renderItem={renderItem}
            numColumns={2}
            columnWrapperStyle={{ gap: 14, paddingHorizontal: 16 }}
            contentContainerStyle={{ paddingBottom: 120 }}
            refreshing={false}
            onRefresh={load}
            ListHeaderComponent={
              <View>
                <View style={s.hero}>
                  <Text style={s.heroTitle}>Home-cooked meals, delivered</Text>
                  <Text style={s.heroSub}>Order up to 14 days ahead. Free delivery within {config?.delivery_bands[0]?.max_km ?? 7} km.</Text>
                </View>
                {!user && <Text style={s.notice}><Text style={{ fontWeight: font.bold }}>Browse freely.</Text> To order, you&apos;ll sign in and share your delivery address.</Text>}
                <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={s.strip} accessibilityRole="tablist">
                  {strip.map((d) => {
                    const has = byDate.has(d);
                    const on = d === active;
                    return (
                      <Pressable key={d} disabled={!has} accessibilityRole="tab" accessibilityState={{ selected: on, disabled: !has }} onPress={() => setSelected(d)}
                        style={[s.dayChip, on && { backgroundColor: color.ink }, !has && { opacity: 0.35 }]}>
                        <Text style={[s.dayText, on && { color: color.white }]}>{label(d)}</Text>
                      </Pressable>
                    );
                  })}
                </ScrollView>
                {day && <Text style={s.dayTitle}>{longDay(day.date)}</Text>}
                {day && !day.open && <Text style={s.notice}>Ordering for this day has closed. Pick another day.</Text>}
              </View>
            }
            ListEmptyComponent={<Text style={[s.notice, { marginTop: 24 }]}>The menu for the coming days is being planned.</Text>}
          />
          {meals > 0 && (
            <View style={s.barWrap} pointerEvents="box-none">
              <Pressable accessibilityRole="button" onPress={() => router.push(user ? "/checkout" : "/account")} style={({ pressed }) => [s.bar, shadow, pressed && { opacity: 0.9 }]}>
                <View style={s.count}><Text style={{ color: color.white, fontWeight: font.bold }}>{meals}</Text></View>
                <Text style={s.barText}>{user ? "View cart" : "Sign in to order"}</Text>
                <Text style={s.barText}>{money(itemsCents)}</Text>
              </Pressable>
            </View>
          )}
        </>
      )}
    </Screen>
  );
}

const s = StyleSheet.create({
  hero: { marginHorizontal: 16, marginTop: 12, marginBottom: 4 },
  heroTitle: { color: color.ink, fontSize: 22, fontWeight: font.bold },
  heroSub: { color: color.muted, fontSize: 14, marginTop: 4 },
  meta: { marginHorizontal: 16, marginBottom: 10, color: color.muted, fontSize: 13 },
  heroPill: { alignSelf: "flex-start", backgroundColor: color.white, borderRadius: radius.pill, paddingHorizontal: 14, paddingVertical: 7, marginTop: 14 },
  notice: { marginHorizontal: 16, marginBottom: 8, padding: 14, borderRadius: radius.md, backgroundColor: color.surface, color: color.ink, fontSize: 14 },
  strip: { paddingHorizontal: 16, paddingVertical: 10, gap: 8 },
  dayChip: { minHeight: 44, paddingHorizontal: 18, borderRadius: radius.pill, backgroundColor: color.surface, justifyContent: "center" },
  dayText: { fontWeight: font.semi, fontSize: 15 },
  dayTitle: { fontSize: 18, fontWeight: font.bold, marginHorizontal: 16, marginTop: 8, marginBottom: 14 },
  cell: { flex: 1, marginBottom: 22 },
  photo: { width: "100%", aspectRatio: 4 / 3, borderRadius: radius.md },
  tag: { position: "absolute", left: 8, top: 8, backgroundColor: color.white, borderRadius: radius.pill, paddingHorizontal: 9, paddingVertical: 3 },
  tagText: { fontSize: 11, fontWeight: font.bold },
  addWrap: { position: "absolute", right: 8, bottom: 8 },
  add: { width: 44, height: 44, borderRadius: 22, backgroundColor: color.white, alignItems: "center", justifyContent: "center" },
  name: { fontSize: 16, fontWeight: font.bold, marginTop: 8 },
  price: { fontSize: 15, fontWeight: font.semi, marginTop: 2 },
  desc: { fontSize: 13, color: color.muted, marginTop: 2 },
  barWrap: { position: "absolute", left: 0, right: 0, bottom: 12, paddingHorizontal: 16 },
  bar: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", backgroundColor: color.ink, borderRadius: radius.pill, paddingHorizontal: 20, minHeight: 56 },
  barText: { color: color.white, fontSize: 16, fontWeight: font.bold },
  count: { minWidth: 28, height: 28, borderRadius: 14, backgroundColor: color.brand, alignItems: "center", justifyContent: "center", paddingHorizontal: 6 },
});
