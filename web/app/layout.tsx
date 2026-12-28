import { DecisionProvider } from "@/components/Decision";
import type { Metadata, Viewport } from "next";
import "./globals.css";
import { Notifications } from "@/components/Notifications";
import { SessionProvider } from "@/components/session";
import { CustomerFooter } from "@/components/CustomerFooter";
import { Header } from "@/components/Header";

export const metadata: Metadata = {
  icons: { icon: "/brand/icon.png", apple: "/brand/icon.png" },
  title: "Mother's Den Tiffin Service — fresh home-cooked meals",
  description: "Home-cooked tiffins delivered to your door. Order a day, a week or a fortnight ahead.",
};
export const viewport: Viewport = { width: "device-width", initialScale: 1, themeColor: "#ffffff" };

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en-AU">
      <body className="min-h-screen">
        <SessionProvider>
          <Notifications>
            <Header />
            <DecisionProvider>{children}</DecisionProvider>
            <CustomerFooter />
          </Notifications>
        </SessionProvider>
      </body>
    </html>
  );
}
