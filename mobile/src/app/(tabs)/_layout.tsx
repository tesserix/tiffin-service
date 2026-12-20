import { Tabs } from "expo-router";
import { color, font } from "@/lib/theme";


export default function TabsLayout() {
  return (
    <Tabs screenOptions={{ headerShown: false, tabBarActiveTintColor: color.brand, tabBarInactiveTintColor: color.muted,
      tabBarLabelStyle: { fontWeight: font.semi, fontSize: 13, marginBottom: 10 }, tabBarIconStyle: { display: "none" }, tabBarStyle: { borderTopColor: color.line } }}>
      <Tabs.Screen name="index" options={{ title: "Menu" }} />
      <Tabs.Screen name="rewards" options={{ title: "Rewards" }} />
      <Tabs.Screen name="orders" options={{ title: "Orders" }} />
      <Tabs.Screen name="account" options={{ title: "Account" }} />
    </Tabs>
  );
}
