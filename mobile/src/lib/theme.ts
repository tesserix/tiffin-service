import { Platform } from "react-native";

export const color = {
  brand: "#164d3b", brandDark: "#163a2b", brandSoft: "#eef3f0",
  ink: "#182922", muted: "#56655e", line: "#e4e4e2", surface: "#f5f5f4", white: "#ffffff",
  leaf: "#058a4c", leafSoft: "#e3f7ec", danger: "#b3261e", star: "#f5a623",
};

export const radius = { sm: 8, md: 14, lg: 20, pill: 24 };

export const shadow = Platform.select({
  ios: { shadowColor: "#000", shadowOpacity: 0.1, shadowRadius: 8, shadowOffset: { width: 0, height: 3 } },
  default: { elevation: 2 },
});

export const font = { regular: "400" as const, semi: "600" as const, bold: "700" as const, heavy: "700" as const };
