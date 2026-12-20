import { Tabs } from "expo-router";
import { Text } from "react-native";
import { color, font } from "@/lib/theme";

const icon = (glyph: string) => function TabIcon() { return <Text style={{ fontSize: 22 }}>{glyph}</Text>; };

export default function TabsLayout() {
  return (
    <Tabs screenOptions={{ headerShown: false, tabBarActiveTintColor: color.brand, tabBarInactiveTintColor: color.muted,
      tabBarLabelStyle: { fontWeight: font.semi, fontSize: 12 }, tabBarStyle: { borderTopColor: color.line } }}>
      <Tabs.Screen name="index" options={{ title: "Menu", tabBarIcon: icon("🍽️") }} />
      <Tabs.Screen name="orders" options={{ title: "Orders", tabBarIcon: icon("🧾") }} />
      <Tabs.Screen name="account" options={{ title: "Account", tabBarIcon: icon("👤") }} />
    </Tabs>
  );
}
