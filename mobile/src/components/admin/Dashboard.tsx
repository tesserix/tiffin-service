import { Redirect, router } from "expo-router";
import { Pressable, ScrollView, Text, View } from "react-native";
import { Loading, Screen } from "@/components/ui";
import { useSession } from "@/lib/session";
import { groups, toolsFor } from "@/lib/workspace";
import { addDays, longDay, money } from "@/lib/format";
import { color, font, radius } from "@/lib/theme";
import type { Overview } from "@/lib/types";
import { Data, styles as s } from "./shared";

export function Dashboard() {
  const {user, ready, config} = useSession();
  if (!ready) return <Screen><Loading /></Screen>;
  const tools = toolsFor(user);
  if (!user || !tools.length) return <Redirect href="/account" />;
  const day = config?.today;
  return <Screen><ScrollView contentContainerStyle={s.page}>
    <View style={{backgroundColor: color.brand, padding: 20, borderRadius: radius.lg, gap: 8}}>
      <Text style={{color: color.brandSoft}}>{day ? longDay(day) : "Mother’s Den"}</Text>
      <Text accessibilityRole="header" style={{fontSize: 26, fontWeight: font.bold, color: color.white}}>
        {user.is_admin ? "Owner dashboard" : user.is_chef ? "Kitchen workspace" : "Delivery workspace"}
      </Text>
      <Text style={{color: color.white}}>{user.name || user.email}</Text>
    </View>
    {user.is_admin && day && <Data<Overview> path={"/admin/analytics?from=" + addDays(day,-6) + "&to=" + day}>
      {data => <View style={s.card}>
        <Text style={s.note}>Last 7 days</Text>
        <Text style={s.title}>{money(data.revenue_cents)} · {data.orders} orders</Text>
        <Text style={s.note}>{data.customers} customers · {data.new_customers} new</Text>
        {data.top_items?.slice(0,3).map(item => <Text key={item.name}>{item.qty} × {item.name}</Text>)}
      </View>}
    </Data>}
    {Object.entries(groups).map(([title, entries]) => {
      const allowed = entries.filter(tool => tools.includes(tool));
      return allowed.length > 0 && <View key={title} style={{gap: 10}}>
        <Text accessibilityRole="header" style={s.title}>{title}</Text>
        <View style={s.row}>{allowed.map(tool =>
          <Pressable key={tool} accessibilityRole="button" onPress={() => router.push({pathname: "/manage", params: {tool}})}
            style={({pressed}) => ({width: "48%", minHeight: 66, borderRadius: radius.md, backgroundColor: pressed ? color.brandSoft : color.surface,
              padding: 14, justifyContent: "center"})}>
            <Text style={{fontSize: 16, fontWeight: font.semi, color: color.brand}}>{tool}  ›</Text>
          </Pressable>)}</View>
      </View>;
    })}
  </ScrollView></Screen>;
}
