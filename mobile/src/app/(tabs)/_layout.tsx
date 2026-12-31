import { staffAreas } from "@/lib/portal";
import { useSession } from "@/lib/session";
import { Tabs } from "expo-router";
import { color, font } from "@/lib/theme";


export default function TabsLayout() {
  const { user } = useSession();
  const portal = process.env.EXPO_PUBLIC_PORTAL;
  return (
    <Tabs screenOptions={{ headerShown: false, tabBarActiveTintColor: color.brand, tabBarInactiveTintColor: color.muted,
      tabBarLabelStyle: { fontWeight: font.semi, fontSize: 12, marginBottom: 10 }, tabBarIconStyle: { display: "none" }, tabBarStyle: { borderTopColor: color.line } }}>
      <Tabs.Screen name="index" options={{ title: "Menu", href: portal === "admin" ? null : "/" }} />
      <Tabs.Protected guard={portal !== "admin"}>
      <Tabs.Screen name="rewards" options={{ title: "Rewards" }} />
      <Tabs.Screen name="orders" options={{ title: "Orders" }} />
      </Tabs.Protected>
      <Tabs.Protected guard={portal !== "customer"}>
      <Tabs.Screen name="work" options={{ title: "Work", href: staffAreas(user).length ? "/work" : null }} />
      </Tabs.Protected>
      <Tabs.Screen name="account" options={{ title: "Account" }} />
    </Tabs>
  );
}
