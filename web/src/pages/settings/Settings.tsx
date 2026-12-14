import { useTranslation } from "react-i18next";
import { Navigate, NavLink, useParams } from "react-router";
import { PageHeader } from "@/components/PageHeader";
import { useApp } from "@/context/app-context";
import { cn } from "@/lib/utils";
import AccountTab from "./AccountTab";
import AdminTab from "./AdminTab";
import ApiKeysTab from "./ApiKeysTab";
import McpTab from "./McpTab";
import StatisticsTab from "./StatisticsTab";

type TabKey = "account" | "statistics" | "apiKeys" | "admin" | "mcp";

const TABS: { key: TabKey; admin?: boolean }[] = [
  { key: "account" },
  { key: "statistics" },
  { key: "apiKeys" },
  { key: "admin", admin: true },
  { key: "mcp", admin: true },
];

export default function Settings() {
  const { tab } = useParams();
  const { user } = useApp();
  const { t: tr } = useTranslation("settings");
  const visible = TABS.filter((t) => !t.admin || user?.admin);
  const current = visible.find((t) => t.key === tab);
  if (!current) return <Navigate to="/settings/account" replace />;

  return (
    <>
      <PageHeader
        title={tr("page.title")}
        documentTitle={tr("page.documentTitle", {
          tab: tr(`page.tabs.${current.key}`),
        })}
        subtitle={tr("page.subtitle")}
        showInterval={false}
      />
      <nav aria-label={tr("page.navLabel")} className="mb-6 border-b">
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
                {tr(`page.tabs.${t.key}`)}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      {current.key === "account" && <AccountTab />}
      {current.key === "statistics" && <StatisticsTab />}
      {current.key === "apiKeys" && <ApiKeysTab />}
      {current.key === "admin" && <AdminTab />}
      {current.key === "mcp" && <McpTab />}
    </>
  );
}
