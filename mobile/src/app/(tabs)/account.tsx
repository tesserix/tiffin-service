import { useEffect, useState } from "react";
import { KeyboardAvoidingView, Platform, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { Button, Loading, Screen } from "@/components/ui";
import { api } from "@/lib/api";
import { useSession } from "@/lib/session";
import { color, font, radius } from "@/lib/theme";

const demos = [
  { label: "Continue as Asha (demo customer)", email: "asha@example.com", name: "Asha Kapoor" },
  { label: "Continue as Tom (demo customer)", email: "tom@example.com", name: "Tom Walker" },
];

export function Field({ label, ...p }: { label: string } & React.ComponentProps<typeof TextInput>) {
  return (
    <View style={{ marginBottom: 14 }}>
      <Text style={s.label}>{label}</Text>
      <TextInput accessibilityLabel={label} placeholderTextColor={color.muted} style={s.input} {...p} />
    </View>
  );
}

export default function Account() {
  const { user, address, ready, login, logout, refresh } = useSession();
  const [email, setEmail] = useState("");
  const [form, setForm] = useState({ name: "", phone: "", line1: "", suburb: "", postcode: "", instructions: "" });
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (user) setForm({ name: user.name, phone: user.phone, line1: address?.line1 ?? "", suburb: address?.suburb ?? "", postcode: address?.postcode ?? "", instructions: address?.instructions ?? "" });
  }, [user, address]);

  const guard = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    setSaved(false);
    try {
      await fn();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if (!ready) return <Screen><Loading /></Screen>;
  return (
    <Screen>
      <KeyboardAvoidingView style={{ flex: 1 }} behavior={Platform.OS === "ios" ? "padding" : "height"}>
        <ScrollView contentContainerStyle={{ padding: 20, paddingBottom: 60 }} keyboardShouldPersistTaps="handled">
          {!user ? (
            <>
              <Text style={s.title}>Sign in to order</Text>
              <Text style={s.sub}>You can browse without an account. To order we need your phone and delivery address, so we can deliver and keep you updated. Google sign-in arrives with the AWS release; this is a local test login.</Text>
              {demos.map((d) => <Button key={d.email} label={d.label} variant="dark" disabled={busy} style={{ marginBottom: 10 }} onPress={() => guard(() => login(d.email, d.name))} />)}
              <View style={{ height: 14 }} />
              <Field label="Or any email" value={email} onChangeText={setEmail} autoCapitalize="none" keyboardType="email-address" placeholder="you@example.com" />
              <Button label="Continue" disabled={busy || !email.includes("@")} onPress={() => guard(() => login(email, ""))} />
            </>
          ) : (
            <>
              <Text style={s.title}>Your details</Text>
              <Text style={s.sub}>Used only to deliver your meals. Owners see a masked version in lists.</Text>
              <Field label="Name" value={form.name} onChangeText={(v) => setForm({ ...form, name: v })} textContentType="name" />
              <Field label="Mobile" value={form.phone} onChangeText={(v) => setForm({ ...form, phone: v })} keyboardType="phone-pad" textContentType="telephoneNumber" />
              <Field label="Street address" value={form.line1} onChangeText={(v) => setForm({ ...form, line1: v })} textContentType="streetAddressLine1" />
              <View style={{ flexDirection: "row", gap: 12 }}>
                <View style={{ flex: 2 }}><Field label="Suburb" value={form.suburb} onChangeText={(v) => setForm({ ...form, suburb: v })} /></View>
                <View style={{ flex: 1 }}><Field label="Postcode" value={form.postcode} onChangeText={(v) => setForm({ ...form, postcode: v })} keyboardType="number-pad" textContentType="postalCode" /></View>
              </View>
              <Field label="Delivery notes" value={form.instructions} onChangeText={(v) => setForm({ ...form, instructions: v })} placeholder="Gate code, leave at door…" />
              {error && <Text style={s.error} accessibilityRole="alert">{error}</Text>}
              {saved && <Text style={s.ok} accessibilityRole="alert">Saved.</Text>}
              <Button label="Save details" disabled={busy} onPress={() => guard(async () => {
                await api("/me", { method: "PUT", body: { name: form.name, phone: form.phone } });
                await api("/me/address", { method: "PUT", body: { line1: form.line1, suburb: form.suburb, postcode: form.postcode, instructions: form.instructions } });
                await refresh();
                setSaved(true);
              })} />
              <Text style={s.email}>{user.email}</Text>
              <Button label="Sign out" variant="ghost" onPress={logout} />
            </>
          )}
          {!user && error && <Text style={s.error} accessibilityRole="alert">{error}</Text>}
        </ScrollView>
      </KeyboardAvoidingView>
    </Screen>
  );
}

const s = StyleSheet.create({
  title: { fontSize: 28, fontWeight: font.heavy, marginBottom: 6 },
  sub: { color: color.muted, marginBottom: 20, lineHeight: 20 },
  label: { fontSize: 14, fontWeight: font.semi, marginBottom: 6 },
  input: { minHeight: 48, borderRadius: radius.md, backgroundColor: color.surface, paddingHorizontal: 14, fontSize: 16, color: color.ink },
  error: { color: color.danger, backgroundColor: "#fdeceb", padding: 12, borderRadius: radius.sm, marginBottom: 12 },
  ok: { color: color.leaf, backgroundColor: color.leafSoft, padding: 12, borderRadius: radius.sm, marginBottom: 12 },
  email: { color: color.muted, textAlign: "center", marginVertical: 16 },
});
