import { Redirect, Stack, useLocalSearchParams } from "expo-router";
import { KeyboardAvoidingView, Platform, ScrollView } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { useSession } from "@/lib/session";
import { toolsFor, type Tool } from "@/lib/workspace";
import { Data, styles } from "@/components/admin/shared";
import { Capacity, Dishes, Menu, Portions, Recipes } from "@/components/admin/Planning";
import { Finance, Inventory, Preferences, Team, Entry } from "@/components/admin/Business";
import { Loyalty, Marketing, Reviews } from "@/components/admin/Engagement";
import { Customers, Messages } from "@/components/admin/Service";
import { WorkQueue } from "./(tabs)/work";

export default function Manage() {
  const {user} = useSession();
  const {tool} = useLocalSearchParams<{tool:string}>();
  const allowed = toolsFor(user).find(t => t === tool);
  if (!allowed || !user) return <Redirect href="/" />;
  if (allowed === "Kitchen" || allowed === "Deliveries") {
    return <><Stack.Screen options={{title:allowed}} /><WorkQueue initial={allowed} /></>;
  }
  return <SafeAreaView edges={["bottom"]} style={{flex:1}}>
    <Stack.Screen options={{title:allowed}} />
    <KeyboardAvoidingView style={{flex:1}} behavior={Platform.OS === "ios" ? "padding" : "height"}>
      <ScrollView key={allowed} keyboardShouldPersistTaps="handled" contentContainerStyle={styles.page}>
        <Panel tool={allowed} owner={user.is_admin} />
      </ScrollView>
    </KeyboardAvoidingView>
  </SafeAreaView>;
}

function Panel({tool,owner}: {tool:Tool; owner:boolean}) {
  switch (tool) {
    case "Dishes": return <Dishes />;
    case "Recipes": return <Recipes owner={owner} />;
    case "Portions": return <Portions />;
    case "Capacity": return <Capacity />;
    case "Customers":
    case "Manual order": return <Customers manual={tool === "Manual order"} />;
    case "Messages": return <Messages />;
    case "Settings": return <Preferences />;
    case "Finance": return <Finance />;
    case "Team": return <Team />;
    case "Reviews": return <Reviews owner={owner} />;
    case "Loyalty": return <Loyalty />;
    case "Marketing": return <Marketing />;
    case "Expenses":
    case "Menu":
    case "Inventory": return <Data<{today:string}> path="/config">{({today},reload) =>
      tool === "Menu" ? <Menu today={today} /> : tool === "Expenses" ? <Entry day={today} owner={false} done={reload} /> : <Inventory today={today} />}</Data>;
  }
}
