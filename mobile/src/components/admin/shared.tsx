import { useFocusEffect } from "expo-router";
import { useCallback, useRef, useState, type ReactNode } from "react";
import { Alert, Pressable, StyleSheet, Text, TextInput, View, type TextInputProps } from "react-native";
import { Button, ErrorState, Loading } from "@/components/ui";
import { api } from "@/lib/api";
import { color, font, radius } from "@/lib/theme";

export const styles = StyleSheet.create({
  page: { padding: 18, gap: 16, paddingBottom: 60 },
  row: { flexDirection: "row", alignItems: "center", flexWrap: "wrap", gap: 10 },
  card: { backgroundColor: color.white, borderRadius: radius.lg, padding: 16, gap: 12, borderWidth: 1, borderColor: color.line },
  title: { fontSize: 19, fontWeight: font.bold, color: color.ink },
  note: { fontSize: 15, lineHeight: 22, color: color.muted },
  field: { minHeight: 48, padding: 12, fontSize: 16, color: color.ink, backgroundColor: color.surface, borderRadius: radius.sm },
});

export function Input({label, ...props}: TextInputProps & {label: string}) {
  return <View style={{gap: 6}}><Text style={styles.note}>{label}</Text>
    <TextInput accessibilityLabel={label} style={styles.field} {...props} /></View>;
}

export function Choice({label, checked, toggle}: {label: string; checked: boolean; toggle: () => void}) {
  return <Pressable accessibilityRole="checkbox" accessibilityState={{checked}} onPress={toggle}
    style={{minHeight: 48, justifyContent: "center", backgroundColor: checked ? color.brandSoft : color.surface, padding: 12, borderRadius: radius.sm}}>
    <Text style={{color: color.brand, fontWeight: font.semi}}>{checked ? "✓  " : "○  "}{label}</Text>
  </Pressable>;
}

export function Data<T>({path, children}: {path: string; children: (value: T, reload: () => void) => ReactNode}) {
  const [result, setResult] = useState<{path: string; value: T}>();
  const [error, setError] = useState("");
  const [version, setVersion] = useState(0);
  const reload = () => setVersion(v => v + 1);
  useFocusEffect(useCallback(() => {
    let active = true;
    setResult(undefined);
    setError("");
    api<T>(path).then(value => { if (active) setResult({path, value}); })
      .catch((e: Error) => { if (active) setError(e.message); });
    return () => { active = false; };
  }, [path, version]));
  if (error) return <ErrorState message={error} onRetry={reload} />;
  if (!result || result.path !== path) return <Loading />;
  return <>{children(result.value, reload)}</>;
}

export function Save({label, detail, run, done, disabled}: {
  label: string; detail: string; run: () => Promise<unknown>; done: () => void; disabled?: boolean;
}) {
  const lock = useRef(false);
  const [busy, setBusy] = useState(false);
  async function submit() {
    if (lock.current) return;
    lock.current = true;
    setBusy(true);
    try {
      await run();
      done();
      Alert.alert("Saved", detail);
    } catch (e) {
      Alert.alert("Couldn’t confirm this change", (e as Error).message + " Check the current record before retrying.");
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }
  return <Button label={busy ? "Saving…" : label} disabled={disabled || busy} onPress={() =>
    Alert.alert(label + "?", detail, [{text: "Cancel", style: "cancel"}, {text: "Confirm", onPress: submit}])} />;
}

// Keep a stable operation ID across retries of the same form submission.
export function useAttempt() {
  const last = useRef({key:"", id:""});
  return (body: object) => {
    const key = JSON.stringify(body);
    if (key !== last.current.key) {
      const id = "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, c => {
        const n = Math.floor(Math.random()*16);
        return (c === "x" ? n : (n & 3) | 8).toString(16);
      });
      last.current = {key, id};
    }
    return last.current.id;
  };
}
