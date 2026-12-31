import { Dashboard } from "@/components/admin/Dashboard";
import { Image } from "expo-image";
import { router } from "expo-router";
import { useCallback, useEffect, useMemo, useState } from "react";
import { availableItem, matchesDish, mealPrice, parseItem } from "@/lib/portal";
import { TextInput, FlatList, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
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

export default function Home() {
  return process.env.EXPO_PUBLIC_PORTAL === "admin" ? <Dashboard /> : <MenuScreen />;
}

function MenuScreen() {
  const { config, user } = useSession();
  const { cart, meals, setQty, prune } = useCart();
  const [days, setDays] = useState<MenuDay[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<string | null>(null);

  const load = useCallback(() => {
    api<{ days: MenuDay[] }>("/menu")
      .then((r) => { setError(null); setDays(r.days); prune(new Set(r.days.filter((d) => d.open).map((d) => d.date))); })
      .catch((e: Error) => setError(e.message));
  }, [prune]);
  useEffect(load, [load]);

  const byDate = useMemo(() => new Map((days ?? []).map((d) => [d.date, d])), [days]);
  const strip = days?.map((d) => d.date) ?? [];
  const needsReview = Object.entries(cart).some(([date, lines]) => Object.keys(lines).some((key) => {
    const { item_id, size } = parseItem(key);
    return !availableItem(byDate.get(date), item_id, size);
  }));
  const active = selected && byDate.has(selected) ? selected : (days?.find((d) => d.open) ?? days?.[0])?.date ?? null;
  const day = active ? byDate.get(active) : undefined;
  const items = useMemo(() => (day?.items ?? []).filter(i => matchesDish(i, query)).sort((a, b) => (a.kind === b.kind ? 0 : a.kind === "thali" ? -1 : 1)), [day, query]);
  const itemsCents = Object.entries(cart).reduce((sum, [date, lines]) =>
    sum + Object.entries(lines).reduce((t, [id, q]) => {
      const {item_id, size} = parseItem(id);
      const item = byDate.get(date)?.items.find(i => i.id === item_id);
      return t + q * (item ? mealPrice(item, size) : 0);
    }, 0), 0);

  const label = (d: string) => (config && d === config.today ? "Today" : config && d === addDays(config.today, 1) ? "Tomorrow" : shortDay(d));

  const renderItem = ({ item }: { item: Item }) => {
    const options = item.sizes?.length ? item.sizes : [{size: "", portion: item.portion, price_cents: item.price_cents}];
    const closed = day && !day.open;
    return (
      <View style={s.cell}>
        <View>
          <Photo photoKey={item.photo_key} name={item.name} kind={item.kind} style={s.photo} />
          {item.kind === "thali" && <View style={s.tag}><Text style={s.tagText}>Thali</Text></View>}
        </View>
        <Text style={s.name}>{item.name}</Text>
        <Text style={s.desc}>{item.description.replace(/\s*·?\s*Photo credits:.*$/i, "")}</Text>
        {options.map(({size, price_cents, portion}) => {
          const key = size ? item.id + "@" + size : item.id;
          const name = item.name + " " + size;
          const qty = day ? cart[day.date]?.[key] ?? 0 : 0;
          return <View key={key} style={{ flexDirection: "row", alignItems: "center", justifyContent: "space-between", flexWrap: "wrap", gap: 8, marginTop: 12 }}>
            <View><Text style={s.price}>{size && size + " · "}{money(price_cents)}</Text>{!!portion && <Text style={s.desc}>{portion} per serving</Text>}</View>
            {!closed && day && (qty ? <Stepper qty={qty} label={name} onChange={n => setQty(day.date, key, n)} /> :
              <Pressable accessibilityRole="button" accessibilityLabel={"Add " + name} onPress={() => setQty(day.date, key, 1)}
                style={({pressed}) => [s.add, {opacity: pressed ? .75 : 1}]}><Text style={{color: color.white, fontWeight: font.bold}}>＋ Add</Text></Pressable>)}
          </View>;
        })}
      </View>
    );
  };

  return (
    <Screen>
      {error ? <ErrorState message={error} onRetry={() => { setError(null); load(); }} /> : !days ? <Loading /> : (
        <>
          <FlatList
            data={items}
            keyExtractor={(i) => i.id}
            renderItem={renderItem}
            keyboardShouldPersistTaps="handled"
            contentContainerStyle={{ paddingBottom: 120 }}
            refreshing={false}
            onRefresh={load}
            ListHeaderComponent={
              <View>
                <View style={s.hero}>
                  <Image source={require("../../../assets/images/mothers-den.png")} accessibilityLabel="Mother’s Den" style={s.logo} contentFit="contain" />
                  <View style={{ flex: 1 }}>
                    <Text style={s.heroTitle}>Home-cooked meals, delivered</Text>
                    <Text style={s.heroSub}>Plan up to 14 days ahead.</Text>
                    {config?.delivery_bands?.[0]?.cents === 0 && <Text style={s.heroSub}>Free delivery within {config.delivery_bands[0].max_km} km</Text>}
                  </View>
                </View>
                {!user && <Text style={s.notice}><Text style={{ fontWeight: font.bold }}>Browse freely.</Text> To order, you&apos;ll sign in and share your delivery address.</Text>}
                <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={s.strip} accessibilityRole="tablist">
                  {strip.map((d) => {
                    const delivery = byDate.get(d);
                    const on = d === active;
                    return (
                      <Pressable key={d} accessibilityRole="tab" accessibilityState={{ selected: on }} onPress={() => { setQuery(""); setSelected(d); }}
                        style={({ pressed }) => [s.dayChip, on && { backgroundColor: color.brand }, pressed && { opacity: 0.75 }]}>
                        <Text style={[s.dayText, on && { color: color.white }]}>{label(d)}{delivery?.open ? "" : delivery?.reason === "sold_out" ? " · Sold out" : " · Closed"}</Text>
                      </Pressable>
                    );
                  })}
                </ScrollView>
                {day && <Text style={s.dayTitle}>{longDay(day.date)}</Text>}
                {day?.open && <Text style={s.meta}>Delivery {clock12(day.delivery_start)} – {clock12(day.delivery_end)}</Text>}
                {!!day?.note && <Text style={s.notice}>{day.note}</Text>}
                {!!day?.items.length && <TextInput clearButtonMode="while-editing" accessibilityLabel="Search dishes" placeholder="Search dishes" value={query} onChangeText={setQuery}
                  style={{ margin: 16, marginTop: 4, paddingHorizontal: 16, minHeight: 48, borderRadius: radius.md, backgroundColor: color.surface, fontSize: 16 }} />}
                {day && !day.open && <Text style={s.notice}>{closedText[day.reason ?? "cutoff"]} Pick another day.</Text>}
              </View>
            }
            ListEmptyComponent={day && !day.open ? undefined : <Text style={[s.notice, { marginTop: 24 }]}>{query ? "No matches. Try another dish." : "The next menu is being planned. Please check back soon."}</Text>}
          />
          {meals > 0 && (
            <View style={s.barWrap} pointerEvents="box-none">
              <Pressable accessibilityRole="button" onPress={() => router.push(user ? "/checkout" : "/account")} style={({ pressed }) => [s.bar, shadow, pressed && { opacity: 0.9 }]}>
                <View style={s.count}><Text style={{ color: color.white, fontWeight: font.bold }}>{meals}</Text></View>
                <Text style={s.barText}>{user ? needsReview ? "Review cart" : "View cart" : "Sign in to order"}</Text>
                {!needsReview && <Text style={s.barText}>{money(itemsCents)}</Text>}
              </Pressable>
            </View>
          )}
        </>
      )}
    </Screen>
  );
}

const s = StyleSheet.create({
  hero: { margin: 16, backgroundColor: "#fff3d5", padding: 14, borderRadius: radius.lg, flexDirection: "row", alignItems: "center", gap: 12 },
  logo: { width: 88, height: 88, borderRadius: 44 },
  heroTitle: { color: color.brandDark, fontSize: 20, fontWeight: font.bold },
  heroSub: { color: color.brandDark, fontSize: 14, marginTop: 4 },
  meta: { marginHorizontal: 16, marginBottom: 10, color: color.muted, fontSize: 13 },
  heroPill: { alignSelf: "flex-start", backgroundColor: color.white, borderRadius: radius.pill, paddingHorizontal: 14, paddingVertical: 7, marginTop: 14 },
  notice: { marginHorizontal: 16, marginBottom: 8, padding: 14, borderRadius: radius.md, backgroundColor: color.surface, color: color.ink, fontSize: 14 },
  strip: { paddingHorizontal: 16, paddingVertical: 10, gap: 8 },
  dayChip: { minHeight: 44, paddingHorizontal: 18, borderRadius: radius.pill, backgroundColor: color.surface, justifyContent: "center" },
  dayText: { fontWeight: font.semi, fontSize: 15 },
  dayTitle: { fontSize: 18, fontWeight: font.bold, marginHorizontal: 16, marginTop: 8, marginBottom: 14 },
  cell: { marginHorizontal: 16, padding: 14, borderRadius: radius.lg, borderWidth: 1, borderColor: color.line, marginBottom: 16 },
  photo: { width: "100%", aspectRatio: 1.55, borderRadius: radius.md },
  tag: { position: "absolute", left: 8, top: 8, backgroundColor: color.white, borderRadius: radius.pill, paddingHorizontal: 9, paddingVertical: 3 },
  tagText: { fontSize: 11, fontWeight: font.bold },
  addWrap: { position: "absolute", right: 8, bottom: 8 },
  add: { paddingHorizontal: 18, minHeight: 44, borderRadius: radius.md, backgroundColor: color.brand, alignItems: "center", justifyContent: "center" },
  name: { fontSize: 16, fontWeight: font.bold, marginTop: 8 },
  price: { fontSize: 15, fontWeight: font.semi, marginTop: 2 },
  desc: { fontSize: 13, color: color.muted, marginTop: 2 },
  barWrap: { position: "absolute", left: 0, right: 0, bottom: 12, paddingHorizontal: 16 },
  bar: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", backgroundColor: color.ink, borderRadius: radius.pill, paddingHorizontal: 20, minHeight: 56 },
  barText: { color: color.white, fontSize: 16, fontWeight: font.bold },
  count: { minWidth: 28, height: 28, borderRadius: 14, backgroundColor: color.brand, alignItems: "center", justifyContent: "center", paddingHorizontal: 6 },
});
