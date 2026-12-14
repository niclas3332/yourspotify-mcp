import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { KeyRound, Loader2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type { ApiKey } from "@/api/types";
import { Panel } from "@/components/Panel";
import {
  EmptyState,
  ErrorState,
  Spinner,
  errorText,
} from "@/components/States";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { DateFormatter, relativeTime } from "@/lib/date";
import { ConfirmDialog, CopyField, SettingsColumns } from "./parts";

export default function ApiKeysTab() {
  return (
    <SettingsColumns>
      <CreateApiKey />
      <ApiKeyList />
    </SettingsColumns>
  );
}

function CreateApiKey() {
  const { t } = useTranslation("settings");
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState<string | null>(null);
  const baseUrl = `${window.location.origin}/api/ext/v1`;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    setBusy(true);
    try {
      const res = await api.createApiKey(name.trim());
      setCreated(res.key);
      setName("");
      void queryClient.invalidateQueries({ queryKey: ["api-keys"] });
    } catch (err) {
      toast.error(t("apiKeysTab.create.failed", { error: errorText(err) }));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Panel title={t("apiKeysTab.create.title")}>
      <div className="grid gap-4 text-sm leading-relaxed">
        <p className="text-muted-foreground">{t("apiKeysTab.create.intro")}</p>
        <div className="grid gap-1.5">
          <span className="font-medium">{t("apiKeysTab.create.baseUrl")}</span>
          <CopyField
            value={baseUrl}
            label={t("apiKeysTab.create.baseUrlLabel")}
          />
        </div>
        <form onSubmit={(e) => void submit(e)} className="grid gap-1.5">
          <Label htmlFor="api-key-name">{t("apiKeysTab.create.name")}</Label>
          <div className="flex gap-2">
            <Input
              id="api-key-name"
              value={name}
              maxLength={100}
              placeholder={t("apiKeysTab.create.namePlaceholder")}
              onChange={(e) => setName(e.target.value)}
              autoComplete="off"
            />
            <Button type="submit" disabled={busy || !name.trim()}>
              {busy && (
                <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
              )}
              {t("apiKeysTab.create.submit")}
            </Button>
          </div>
        </form>
        {created && (
          <div className="grid gap-2 rounded-lg border px-3 py-3">
            <p className="font-medium">{t("apiKeysTab.create.createdTitle")}</p>
            <p className="text-muted-foreground">
              {t("apiKeysTab.create.createdText")}
            </p>
            <CopyField
              value={created}
              label={t("apiKeysTab.create.keyLabel")}
            />
            <div>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setCreated(null)}
              >
                {t("apiKeysTab.create.done")}
              </Button>
            </div>
          </div>
        )}
      </div>
    </Panel>
  );
}

function ApiKeyList() {
  const { t } = useTranslation("settings");
  const queryClient = useQueryClient();
  const q = useQuery({ queryKey: ["api-keys"], queryFn: api.apiKeys });
  const [toRevoke, setToRevoke] = useState<ApiKey | null>(null);
  const list = q.data ?? [];

  return (
    <Panel
      title={t("apiKeysTab.list.title")}
      description={t("apiKeysTab.list.description")}
    >
      {q.isLoading && <Spinner />}
      {q.isError && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {q.data && list.length === 0 && (
        <EmptyState
          title={t("apiKeysTab.list.emptyTitle")}
          icon={<KeyRound className="size-5" aria-hidden />}
        >
          {t("apiKeysTab.list.emptyText")}
        </EmptyState>
      )}
      {list.length > 0 && (
        <ul className="grid">
          {list.map((k) => (
            <li
              key={k.id}
              className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t py-3 first:border-t-0 first:pt-0"
            >
              <div className="min-w-0 flex-1 basis-48">
                <p className="truncate text-sm font-medium">{k.name}</p>
                <p className="text-muted-foreground truncate text-xs">
                  {k.prefix}…
                </p>
                <dl className="text-muted-foreground mt-1 grid grid-cols-[auto_1fr] gap-x-2 text-xs">
                  <dt>{t("apiKeysTab.list.created")}</dt>
                  <dd className="tabular">
                    {DateFormatter.dayMonthYear(new Date(k.createdAt))}
                  </dd>
                  <dt>{t("apiKeysTab.list.lastUsed")}</dt>
                  <dd>
                    {k.lastUsedAt ? (
                      <time
                        dateTime={k.lastUsedAt}
                        title={DateFormatter.dateTime(new Date(k.lastUsedAt))}
                      >
                        {relativeTime(new Date(k.lastUsedAt))}
                      </time>
                    ) : (
                      t("apiKeysTab.list.never")
                    )}
                  </dd>
                </dl>
              </div>
              <Button
                variant="outline"
                size="sm"
                className="text-destructive-foreground"
                onClick={() => setToRevoke(k)}
              >
                {t("apiKeysTab.list.revoke")}
              </Button>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={toRevoke !== null}
        title={t("apiKeysTab.list.confirmTitle")}
        description={t("apiKeysTab.list.confirmDescription", {
          name: toRevoke?.name ?? "",
        })}
        confirmLabel={t("apiKeysTab.list.revoke")}
        destructive
        onClose={() => setToRevoke(null)}
        onConfirm={async () => {
          if (!toRevoke) return;
          try {
            await api.revokeApiKey(toRevoke.id);
            toast.success(t("apiKeysTab.list.revoked"));
          } catch (err) {
            toast.error(
              t("apiKeysTab.list.revokeFailed", { error: errorText(err) }),
            );
          } finally {
            void queryClient.invalidateQueries({ queryKey: ["api-keys"] });
          }
        }}
      />
    </Panel>
  );
}
