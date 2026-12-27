import type { NextConfig } from "next";

const apiUrl = process.env.API_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  output: process.env.NEXT_PUBLIC_AUTH_MODE === "cognito" ? "export" : "standalone",
  rewrites: process.env.NEXT_PUBLIC_AUTH_MODE === "cognito" ? undefined : async () => {
    return [
      { source: "/api/:path*", destination: `${apiUrl}/api/:path*` },
      { source: "/media/:key", destination: `${apiUrl}/media/:key` },
    ];
  },
  turbopack: {
    rules: {
      "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" },
    },
  },
};

export default nextConfig;
