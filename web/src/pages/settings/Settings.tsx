import { Navigate, NavLink, useParams } from "react-router";
import { PageHeader } from "@/components/PageHeader";
import { useApp } from "@/context/app-context";
import { cn } from "@/lib/utils";
import AccountTab from "./AccountTab";
import AdminTab from "./AdminTab";
import McpTab from "./McpTab";
import StatisticsTab from "./StatisticsTab";

type TabKey = "account" | "statistics" | "admin" | "mcp";

const TABS: { key: TabKey; label: string; admin?: boolean }[] = [
  { key: "account", label: "Konto" },
  { key: "statistics", label: "Statistik" },
  { key: "admin", label: "Admin", admin: true },
  { key: "mcp", label: "MCP", admin: true },
];

export default function Settings() {
  const { tab } = useParams();
  const { user } = useApp();
  const visible = TABS.filter((t) => !t.admin || user?.admin);
  const current = visible.find((t) => t.key === tab);
  if (!current) return <Navigate to="/settings/account" replace />;

  return (
    <>
      <PageHeader
        title="Einstellungen"
        documentTitle={`Einstellungen: ${current.label}`}
        subtitle="Konto, Darstellung, Statistik und Verwaltung dieses Servers."
        showInterval={false}
      />
      <nav aria-label="Bereiche der Einstellungen" className="mb-6 border-b">
        <ul className="-mb-px flex gap-1 overflow-x-auto">
          {visible.map((t) => (
            <li key={t.key}>
              <NavLink
                to={`/settings/${t.key}`}
                className={({ isActive }) =>
                  cn(
                    "inline-flex h-10 items-center border-b-2 px-3 text-[15px] whitespace-nowrap transition-colors",
                    isActive
                      ? "border-primary text-foreground font-semibold"
                      : "text-muted-foreground hover:text-foreground border-transparent",
                  )
                }
              >
                {t.label}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      {current.key === "account" && <AccountTab />}
      {current.key === "statistics" && <StatisticsTab />}
      {current.key === "admin" && <AdminTab />}
      {current.key === "mcp" && <McpTab />}
    </>
  );
}
