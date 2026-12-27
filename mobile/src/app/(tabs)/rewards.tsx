import { router, useFocusEffect } from "expo-router";
import { useCallback, useState } from "react";
import { Alert, ScrollView, Share, StyleSheet, Text, View } from "react-native";
import { Button, ErrorState, Loading, Screen } from "@/components/ui";
import { api, API_URL } from "@/lib/api";
import { money } from "@/lib/format";
import { useSession } from "@/lib/session";
import { color, font, radius } from "@/lib/theme";
import type { LoyaltySummary, LoyaltyTier, Reward } from "@/lib/types";

function Referrals({ summary, tiers }: { summary: LoyaltySummary; tiers: LoyaltyTier[] }) {
  const code = summary.loyalty_id;
  async function shareInvite() {
    try {
      await Share.share({ message: `Join Mother’s Den with code ${code}. Earn 100 points when delivered food from one order exceeds A$30. ${API_URL}/login?ref=${encodeURIComponent(code)}&next=/rewards` });
    } catch {
      Alert.alert("Couldn’t share link", `Share your code ${code} instead.`);
    }
  }
  return (
    <View style={s.card}>
      <Text style={s.name}>Refer a friend</Text>
      <Text style={s.sub}>Share your code before signup. When delivered food from one order exceeds A$30, your friend gets 100 points. Delivery fees don’t count.</Text>
      <Text style={s.m}>Your bonus depends on your tier when they qualify.</Text>
      <Text style={s.m}>{tiers.map((tier, i) => `${tier.name} ${summary.referral_bonuses[Math.min(i, summary.referral_bonuses.length - 1)]}`).join(" · ")} points</Text>
      <Text selectable style={s.id}>{code}</Text>
      <Button label="Share invite" onPress={shareInvite} />
      <Text style={s.m}>{summary.pending_referrals} pending · {summary.completed_referrals} rewarded · {summary.referral_points} points earned</Text>
      {summary.welcome_pending && <Text style={s.sub}>Your 100 welcome points are pending a qualifying delivery.</Text>}
    </View>
  );
}

export default function Rewards() {
  const { user, config, ready } = useSession();
  const [loaded, setSum] = useState<LoyaltySummary | null>(null);
  const sum = loaded?.user_id === user?.id ? loaded : null;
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
  if (user && !sum) return <Screen><Loading /></Screen>;
  const per = config.loyalty.point_value_cents;

  return (
    <Screen>
      <ScrollView contentContainerStyle={{ padding: 16, paddingBottom: 40 }}>
        <Text style={s.title}>Rewards</Text>
        <Text style={s.sub}>Earn {config.loyalty.points_per_dollar} points per $1 of food. Spend them on extras at checkout on the website.</Text>
        {user && sum ? <View style={s.card}>
          <Text style={s.k}>MEMBER ID</Text>
          <Text style={s.id} accessibilityLabel={`Member ID ${sum.loyalty_id}`}>{sum.loyalty_id}</Text>
          <View style={s.row}>
            <View><Text style={s.k}>BALANCE</Text><Text style={s.v}>{sum.balance.toLocaleString("en-AU")} pts</Text><Text style={s.m}>{money(sum.balance * per)} value</Text></View>
            <View><Text style={s.k}>TIER</Text><Text style={s.v}>{sum.tier}</Text>{sum.next_tier ? <Text style={s.m}>{sum.points_to_next} pts to {sum.next_tier}</Text> : null}</View>
          </View>
        </View> : <Button label="Sign in to see your points" onPress={() => router.push("/account")} />}
        {user && sum && config.loyalty.enabled && <Referrals summary={sum} tiers={config.loyalty.tiers} />}
        <Text style={s.h}>Redeem for</Text>
        {rewards.map((r) => (
          <View key={r.id} style={s.item}>
            <View style={{ flex: 1 }}><Text style={s.name}>{r.name}</Text>{r.description ? <Text style={s.m}>{r.description}</Text> : null}</View>
            <Text style={s.name}>{r.points_cost} pts</Text>
          </View>
        ))}
        {user && sum && <>
        <Text style={s.h}>Recent activity</Text>
        {sum.recent.length === 0 ? <Text style={s.m}>No activity yet. Points are credited when an order is delivered.</Text> : sum.recent.map((e, i) => (
          <View key={i} style={s.item}>
            <View style={{ flex: 1 }}>
              <Text>{e.reason}{e.note ? ` · ${e.note}` : ""}</Text>
              {e.referral_id && <Text selectable style={s.m}>Ref {e.referral_id}</Text>}
            </View>
            <Text style={{ fontWeight: font.semi }}>{e.delta > 0 ? "+" : ""}{e.delta}</Text>
          </View>
        ))}
        </>}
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
