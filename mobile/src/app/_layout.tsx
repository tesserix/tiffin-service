import { Stack } from "expo-router";
import { StatusBar } from "expo-status-bar";
import { CartProvider } from "@/lib/cart";
import { SessionProvider, useSession } from "@/lib/session";

export default function RootLayout() {
  return (
    <SessionProvider>
      <Navigation />
    </SessionProvider>
  );
}

function Navigation() {
  const { user } = useSession();
  return (
    <CartProvider>
      <StatusBar style="dark" />
      <Stack key={user?.id ?? "guest"} screenOptions={{ headerShown: false }}>
        <Stack.Screen name="(tabs)" />
        <Stack.Protected guard={process.env.EXPO_PUBLIC_PORTAL === "admin" && !!user}>
          <Stack.Screen name="manage" options={{ headerShown: true, title: "Workspace", headerBackTitle: "Home" }} />
        </Stack.Protected>
        <Stack.Protected guard={process.env.EXPO_PUBLIC_PORTAL !== "admin"}>
          <Stack.Screen name="checkout" options={{ presentation: "modal" }} />
        </Stack.Protected>
      </Stack>
    </CartProvider>
  );
}
