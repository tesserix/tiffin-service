import { Platform } from "react-native";

export const color = {
  brand: "#ff3008", brandDark: "#d92600", brandSoft: "#ffede9",
  ink: "#191919", muted: "#6b6b6b", line: "#e6e6e6", surface: "#f6f6f6", white: "#ffffff",
  leaf: "#058a4c", leafSoft: "#e3f7ec", danger: "#b3261e", star: "#f5a623",
};

export const radius = { sm: 10, md: 16, lg: 24, pill: 999 };

export const shadow = Platform.select({
  ios: { shadowColor: "#000", shadowOpacity: 0.14, shadowRadius: 8, shadowOffset: { width: 0, height: 3 } },
  default: { elevation: 4 },
});

export const font = { regular: "400" as const, semi: "600" as const, bold: "700" as const, heavy: "800" as const };
