import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { PlugZap } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { McpConnection } from "@/api/types";
import { Panel } from "@/components/Panel";
import {
  EmptyState,
  ErrorState,
  Spinner,
  errorText,
} from "@/components/States";
import { Button } from "@/components/ui/button";
import { DateFormatter, relativeTime } from "@/lib/date";
import { ConfirmDialog, CopyField, SettingsColumns } from "./parts";

export default function McpTab() {
  return (
    <SettingsColumns>
      <McpSetup />
      <McpConnections />
    </SettingsColumns>
  );
}

function Steps({ items }: { items: string[] }) {
  return (
    <ol className="text-muted-foreground grid list-decimal gap-1 pl-5 text-sm leading-relaxed">
      {items.map((s) => (
        <li key={s}>{s}</li>
      ))}
    </ol>
  );
}

function McpSetup() {
  const { t } = useTranslation("settings");
  const url = `${window.location.origin}/mcp`;
  return (
    <Panel title={t("mcpTab.setup.title")}>
      <div className="grid gap-4 text-sm leading-relaxed">
        <p className="text-muted-foreground">{t("mcpTab.setup.intro")}</p>
        <div className="grid gap-1.5">
          <span className="font-medium">{t("mcpTab.setup.address")}</span>
          <CopyField value={url} label={t("mcpTab.setup.addressLabel")} />
        </div>
        <div className="grid gap-1.5">
          <h3 className="font-medium">{t("mcpTab.setup.claudeTitle")}</h3>
          <Steps
            items={[
              t("mcpTab.setup.claudeStep1"),
              t("mcpTab.setup.claudeStep2"),
              t("mcpTab.setup.claudeStep3"),
            ]}
          />
          <p className="text-muted-foreground">
            {t("mcpTab.setup.claudeDesktop")}
          </p>
        </div>
        <div className="grid gap-1.5">
          <h3 className="font-medium">{t("mcpTab.setup.chatgptTitle")}</h3>
          <Steps
            items={[
              t("mcpTab.setup.chatgptStep1"),
              t("mcpTab.setup.chatgptStep2"),
              t("mcpTab.setup.chatgptStep3"),
            ]}
          />
        </div>
        <p className="bg-muted rounded-lg px-3 py-2">
          {t("mcpTab.setup.oauthNote")}
        </p>
      </div>
    </Panel>
  );
}

function McpConnections() {
  const { t } = useTranslation("settings");
  const queryClient = useQueryClient();
  const q = useQuery({
    queryKey: ["mcp-connections"],
    queryFn: api.mcpConnections,
  });
  const [toRevoke, setToRevoke] = useState<McpConnection | null>(null);
  const list = [...(q.data ?? [])].sort(
    (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
  );

  return (
    <Panel
      title={t("mcpTab.connections.title")}
      description={t("mcpTab.connections.description")}
    >
      {q.isLoading && <Spinner />}
      {q.isError && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {q.data && list.length === 0 && (
        <EmptyState
          title={t("mcpTab.connections.emptyTitle")}
          icon={<PlugZap className="size-5" aria-hidden />}
        >
          {t("mcpTab.connections.emptyText")}
        </EmptyState>
      )}
      {list.length > 0 && (
        <ul className="grid">
          {list.map((c) => (
            <li
              key={c.id}
              className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t py-3 first:border-t-0 first:pt-0"
            >
              <div className="min-w-0 flex-1 basis-48">
                <p className="truncate text-sm font-medium">
                  {c.clientName || t("mcpTab.connections.unnamedClient")}
                </p>
                <p className="text-muted-foreground truncate text-xs">
                  {c.redirectHost}
                </p>
                <dl className="text-muted-foreground mt-1 grid grid-cols-[auto_1fr] gap-x-2 text-xs">
                  <dt>{t("mcpTab.connections.connectedSince")}</dt>
                  <dd className="tabular">
                    {DateFormatter.dayMonthYear(new Date(c.createdAt))}
                  </dd>
                  <dt>{t("mcpTab.connections.lastUsed")}</dt>
                  <dd>
                    {c.lastUsedAt ? (
                      <time
                        dateTime={c.lastUsedAt}
                        title={DateFormatter.dateTime(new Date(c.lastUsedAt))}
                      >
                        {relativeTime(new Date(c.lastUsedAt))}
                      </time>
                    ) : (
                      t("mcpTab.connections.never")
                    )}
                  </dd>
                </dl>
              </div>
              <Button
                variant="outline"
                size="sm"
                className="text-destructive-foreground"
                onClick={() => setToRevoke(c)}
              >
                {t("mcpTab.connections.revoke")}
              </Button>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={toRevoke !== null}
        title={t("mcpTab.connections.confirmTitle")}
        description={t("mcpTab.connections.confirmDescription", {
          name: toRevoke?.clientName || t("mcpTab.connections.thisClient"),
        })}
        confirmLabel={t("mcpTab.connections.revoke")}
        destructive
        onClose={() => setToRevoke(null)}
        onConfirm={async () => {
          if (!toRevoke) return;
          try {
            await api.revokeMcpConnection(toRevoke.id);
            toast.success(t("mcpTab.connections.revoked"));
          } catch (err) {
            toast.error(
              t("mcpTab.connections.revokeFailed", { error: errorText(err) }),
            );
          } finally {
            void queryClient.invalidateQueries({
              queryKey: ["mcp-connections"],
            });
          }
        }}
      />
    </Panel>
  );
}
