import { router, useFocusEffect } from "expo-router";
import { useCallback, useState } from "react";
import { ScrollView, StyleSheet, Text, View } from "react-native";
import { Button, Empty, ErrorState, Loading, Screen } from "@/components/ui";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import { useSession } from "@/lib/session";
import { color, font, radius } from "@/lib/theme";
import type { LoyaltySummary, Reward } from "@/lib/types";

export default function Rewards() {
  const { user, config, ready } = useSession();
  const [sum, setSum] = useState<LoyaltySummary | null>(null);
  const [rewards, setRewards] = useState<Reward[]>([]);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      setRewards((await api<{ rewards: Reward[] }>("/rewards")).rewards);
      if (user) setSum(await api<LoyaltySummary>("/me/loyalty"));
    } catch (e) {
      setError((e as Error).message);
    }
  }, [user]);
  useFocusEffect(useCallback(() => { void load(); }, [load]));

  if (!ready || !config) return <Screen><Loading /></Screen>;
  if (error) return <Screen><ErrorState message={error} onRetry={load} /></Screen>;
  if (!user) return <Screen><Empty title="Rewards" body="Sign in to see your points and member ID." action={<Button label="Sign in" onPress={() => router.push("/account")} />} /></Screen>;
  if (!sum) return <Screen><Loading /></Screen>;
  const per = config.loyalty.point_value_cents;

  return (
    <Screen>
      <ScrollView contentContainerStyle={{ padding: 16, paddingBottom: 40 }}>
        <Text style={s.title}>Rewards</Text>
        <Text style={s.sub}>Earn {config.loyalty.points_per_dollar} points per $1 of food. Spend them on extras at checkout on the website.</Text>
        <View style={s.card}>
          <Text style={s.k}>MEMBER ID</Text>
          <Text style={s.id} accessibilityLabel={`Member ID ${sum.loyalty_id}`}>{sum.loyalty_id}</Text>
          <View style={s.row}>
            <View><Text style={s.k}>BALANCE</Text><Text style={s.v}>{sum.balance.toLocaleString("en-AU")} pts</Text><Text style={s.m}>{money(sum.balance * per)} value</Text></View>
            <View><Text style={s.k}>TIER</Text><Text style={s.v}>{sum.tier}</Text>{sum.next_tier ? <Text style={s.m}>{sum.points_to_next} pts to {sum.next_tier}</Text> : null}</View>
          </View>
        </View>
        <Text style={s.h}>Redeem for</Text>
        {rewards.map((r) => (
          <View key={r.id} style={s.item}>
            <View style={{ flex: 1 }}><Text style={s.name}>{r.name}</Text>{r.description ? <Text style={s.m}>{r.description}</Text> : null}</View>
            <Text style={s.name}>{r.points_cost} pts</Text>
          </View>
        ))}
        <Text style={s.h}>Recent activity</Text>
        {sum.recent.length === 0 ? <Text style={s.m}>No activity yet. Points are credited when an order is delivered.</Text> : sum.recent.map((e, i) => (
          <View key={i} style={s.item}><Text style={{ flex: 1 }}>{e.reason}{e.note ? ` · ${e.note}` : ""}</Text><Text style={{ fontWeight: font.semi }}>{e.delta > 0 ? "+" : ""}{e.delta}</Text></View>
        ))}
      </ScrollView>
    </Screen>
  );
}

const s = StyleSheet.create({
  title: { fontSize: 22, fontWeight: font.bold },
  sub: { color: color.muted, marginTop: 4, marginBottom: 16 },
  card: { borderWidth: 1, borderColor: color.line, borderRadius: radius.md, padding: 16 },
  k: { fontSize: 11, color: color.muted, letterSpacing: 1, fontWeight: font.semi },
  id: { fontSize: 20, fontWeight: font.bold, letterSpacing: 1.5, marginVertical: 4, marginBottom: 14 },
  row: { flexDirection: "row", justifyContent: "space-between", borderTopWidth: 1, borderTopColor: color.line, paddingTop: 12 },
  v: { fontSize: 18, fontWeight: font.bold, marginTop: 2 },
  m: { color: color.muted, fontSize: 13 },
  h: { fontSize: 15, fontWeight: font.bold, marginTop: 22, marginBottom: 6 },
  item: { flexDirection: "row", alignItems: "center", gap: 12, paddingVertical: 10, borderTopWidth: 1, borderTopColor: color.line },
  name: { fontWeight: font.semi, fontSize: 15 },
});
