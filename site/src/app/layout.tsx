import type { Metadata } from "next";
import { JetBrains_Mono, Roboto } from "next/font/google";
import "./globals.css";
import { ConsentBanner } from "./consent";
import { ScrollProgress } from "./motion";
import { SiteFooter } from "./site-footer";
import { SiteHeader } from "./site-header";

// Roboto is the one face for body text, headings and the logo (variable, so
// every weight the site uses, 400 to 700, comes from one file).
const sans = Roboto({
  variable: "--font-roboto",
  subsets: ["latin"],
});

const mono = JetBrains_Mono({
  variable: "--font-jetbrains-mono",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: { default: "Aspis: SSH that stays connected", template: "%s · Aspis" },
  description:
    "Sessions that survive a dropped connection, one-time codes to share a terminal, and access control for your servers. No cloud, just your servers.",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en" className={`${sans.variable} ${mono.variable} h-full antialiased`}>
      <body className="flex min-h-full flex-col font-sans">
        <ScrollProgress />
        <SiteHeader />
        {children}
        <SiteFooter />
        <ConsentBanner />
      </body>
    </html>
  );
}
