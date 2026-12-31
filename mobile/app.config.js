module.exports = ({ config }) => {
  const portal = process.env.EXPO_PUBLIC_PORTAL;
  if (!portal) return config;
  if (!["admin", "customer"].includes(portal)) throw new Error("Unknown Android portal");
  return {
    ...config,
    name: portal === "admin" ? "Mother’s Den Admin" : "Mother’s Den",
    scheme: ["app.tesserix.tiffin"],
    android: {
      ...config.android,
      package: `app.tesserix.tiffin.${portal}.test`,
      versionCode: Number(process.env.GITHUB_RUN_NUMBER || 1),
    },
  };
};
