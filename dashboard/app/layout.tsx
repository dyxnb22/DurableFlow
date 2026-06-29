import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "DurableFlow",
  description: "Durable workflow orchestration dashboard",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className="bg-gray-50 text-gray-900 antialiased">
        <nav className="bg-white border-b border-gray-200 px-6 py-3 flex items-center gap-6">
          <span className="font-bold text-gray-800 tracking-tight">DurableFlow</span>
          <a href="/workflows" className="text-sm text-gray-600 hover:text-gray-900">Workflows</a>
          <a href="/runs"      className="text-sm text-gray-600 hover:text-gray-900">Runs</a>
        </nav>
        <main className="max-w-5xl mx-auto px-6 py-8">{children}</main>
      </body>
    </html>
  );
}
