import { Image } from "expo-image";
import type { ReactNode } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, View, type ViewStyle } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { mediaUrl } from "@/lib/api";
import { color, font, radius } from "@/lib/theme";

export const Screen = ({ children }: { children: ReactNode }) => (
  <SafeAreaView style={{ flex: 1, backgroundColor: color.white }} edges={["top"]}>{children}</SafeAreaView>
);

type BtnProps = { label: string; onPress: () => void; variant?: "primary" | "dark" | "ghost" | "danger"; disabled?: boolean; style?: ViewStyle };
export function Button({ label, onPress, variant = "primary", disabled, style }: BtnProps) {
  const bg = { primary: color.brand, dark: color.ink, ghost: color.surface, danger: color.danger }[variant];
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} disabled={disabled} onPress={onPress}
      style={({ pressed }) => [s.btn, { backgroundColor: bg, opacity: disabled ? 0.45 : pressed ? 0.85 : 1 }, style]}>
      <Text style={[s.btnText, { color: variant === "ghost" ? color.ink : color.white }]}>{label}</Text>
    </Pressable>
  );
}

export function Stepper({ qty, onChange, label }: { qty: number; onChange: (n: number) => void; label: string }) {
  return (
    <View style={s.stepper} accessibilityRole="adjustable" accessibilityLabel={label} accessibilityValue={{ text: String(qty) }}>
      <Pressable accessibilityLabel={`Fewer ${label}`} hitSlop={6} onPress={() => onChange(qty - 1)} style={s.stepBtn}><Text style={s.stepGlyph}>−</Text></Pressable>
      <Text style={s.stepQty}>{qty}</Text>
      <Pressable accessibilityLabel={`More ${label}`} hitSlop={6} onPress={() => onChange(qty + 1)} style={s.stepBtn}><Text style={s.stepGlyph}>+</Text></Pressable>
    </View>
  );
}

const emojiFor = (name: string, kind: string) => {
  const n = name.toLowerCase();
  const rules: [string, string][] = [["gulab", "🍮"], ["roti", "🫓"], ["chole", "🫘"], ["rajma", "🫘"], ["chicken", "🍗"], ["paneer", "🧀"], ["dal", "🥣"], ["rice", "🍚"]];
  return rules.find(([k]) => n.includes(k))?.[1] ?? (kind === "thali" ? "🍛" : "🍽️");
};
const tiles = ["#ffe2b8", "#ffd6cf", "#d9f2c2", "#fff0a8"];

export function Photo({ photoKey, name, kind, style }: { photoKey: string; name: string; kind: string; style?: ViewStyle }) {
  if (photoKey) return <Image source={{ uri: mediaUrl(photoKey) }} contentFit="cover" transition={150} accessibilityLabel={name} style={style as object} />;
  return (
    <View accessibilityElementsHidden style={[{ backgroundColor: tiles[(name.length + kind.length) % tiles.length], alignItems: "center", justifyContent: "center" }, style]}>
      <Text style={{ fontSize: 64 }}>{emojiFor(name, kind)}</Text>
    </View>
  );
}

export const Loading = () => <View style={s.center}><ActivityIndicator color={color.brand} /></View>;

export function ErrorState({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <View style={s.center}>
      <Text style={{ color: color.danger, textAlign: "center", marginBottom: 12 }}>{message}</Text>
      <Button label="Try again" variant="dark" onPress={onRetry} />
    </View>
  );
}

export const Empty = ({ title, body, action }: { title: string; body: string; action?: ReactNode }) => (
  <View style={s.center}>
    <Text style={{ fontSize: 20, fontWeight: font.heavy, marginBottom: 6 }}>{title}</Text>
    <Text style={{ color: color.muted, textAlign: "center", marginBottom: 16 }}>{body}</Text>
    {action}
  </View>
);

export const Chip = ({ label, tone = "neutral" }: { label: string; tone?: "neutral" | "good" | "warn" | "bad" }) => {
  const c = { neutral: [color.surface, color.muted], good: [color.leafSoft, color.leaf], warn: [color.brandSoft, color.brandDark], bad: ["#fdeceb", color.danger] }[tone];
  return <View style={{ backgroundColor: c[0], borderRadius: radius.pill, paddingHorizontal: 10, paddingVertical: 3 }}><Text style={{ color: c[1], fontSize: 12, fontWeight: font.semi }}>{label}</Text></View>;
};

export const statusTone = (st: string) => (st === "delivered" ? "good" : st === "cancelled" ? "bad" : st === "placed" ? "neutral" : "warn") as "good" | "bad" | "neutral" | "warn";

const s = StyleSheet.create({
  btn: { minHeight: 48, borderRadius: radius.pill, paddingHorizontal: 22, alignItems: "center", justifyContent: "center" },
  btnText: { fontSize: 16, fontWeight: font.bold },
  stepper: { flexDirection: "row", alignItems: "center", backgroundColor: color.surface, borderRadius: radius.pill },
  stepBtn: { width: 44, height: 44, alignItems: "center", justifyContent: "center" },
  stepGlyph: { fontSize: 22, fontWeight: font.semi },
  stepQty: { minWidth: 22, textAlign: "center", fontSize: 16, fontWeight: font.bold },
  center: { flex: 1, alignItems: "center", justifyContent: "center", padding: 28 },
});
