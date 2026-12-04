import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { PlugZap } from "lucide-react";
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
  const url = `${window.location.origin}/mcp`;
  return (
    <Panel title="MCP-Server">
      <div className="grid gap-4 text-sm leading-relaxed">
        <p className="text-muted-foreground">
          MCP (Model Context Protocol) ist ein offener Standard, über den
          KI-Assistenten wie Claude oder ChatGPT externe Werkzeuge nutzen.
          Verbindest du einen Assistenten mit dieser Adresse, kann er deine
          Hörstatistik abfragen und Spotify steuern, zum Beispiel „Was habe ich
          diesen Monat am meisten gehört?“ beantworten.
        </p>
        <div className="grid gap-1.5">
          <span className="font-medium">Adresse des Servers</span>
          <CopyField value={url} label="MCP-Adresse" />
        </div>
        <div className="grid gap-1.5">
          <h3 className="font-medium">In Claude hinzufügen</h3>
          <Steps
            items={[
              "claude.ai öffnen und zu Einstellungen, dann Konnektoren gehen.",
              "„Benutzerdefinierten Konnektor hinzufügen“ wählen.",
              "Die Adresse oben einfügen und speichern.",
            ]}
          />
          <p className="text-muted-foreground">
            In der Claude-Desktop-App geht es genauso.
          </p>
        </div>
        <div className="grid gap-1.5">
          <h3 className="font-medium">In ChatGPT hinzufügen</h3>
          <Steps
            items={[
              "Einstellungen öffnen und zu „Apps & Konnektoren“ gehen.",
              "Unter „Erweitert“ den Entwicklermodus einschalten.",
              "„Konnektor erstellen“ wählen und die Adresse oben einfügen.",
            ]}
          />
        </div>
        <p className="bg-muted rounded-lg px-3 py-2">
          Beim Verbinden öffnet sich ein Browserfenster. Dort meldest du dich
          mit deinem Spotify-Konto an und gibst den Zugriff frei (OAuth). Nur
          Admin-Konten können sich verbinden.
        </p>
      </div>
    </Panel>
  );
}

function McpConnections() {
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
      title="Verbundene Assistenten"
      description="Diese Programme haben Zugriff über MCP."
    >
      {q.isLoading && <Spinner />}
      {q.isError && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {q.data && list.length === 0 && (
        <EmptyState
          title="Noch kein Assistent verbunden"
          icon={<PlugZap className="size-5" aria-hidden />}
        >
          Sobald du den Server in Claude oder ChatGPT hinzufügst und den Zugriff
          freigibst, erscheint die Verbindung hier.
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
                  {c.clientName || "Unbenannter Client"}
                </p>
                <p className="text-muted-foreground truncate text-xs">
                  {c.redirectHost}
                </p>
                <dl className="text-muted-foreground mt-1 grid grid-cols-[auto_1fr] gap-x-2 text-xs">
                  <dt>Verbunden seit</dt>
                  <dd className="tabular">
                    {DateFormatter.dayMonthYear(new Date(c.createdAt))}
                  </dd>
                  <dt>Zuletzt genutzt</dt>
                  <dd>
                    {c.lastUsedAt ? (
                      <time
                        dateTime={c.lastUsedAt}
                        title={DateFormatter.dateTime(new Date(c.lastUsedAt))}
                      >
                        {relativeTime(new Date(c.lastUsedAt))}
                      </time>
                    ) : (
                      "noch nie"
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
                Zugriff entziehen
              </Button>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={toRevoke !== null}
        title="Zugriff entziehen?"
        description={`${toRevoke?.clientName || "Dieser Client"} kann danach nicht mehr auf deine Daten zugreifen. Um ihn wieder zu nutzen, musst du ihn neu verbinden.`}
        confirmLabel="Zugriff entziehen"
        destructive
        onClose={() => setToRevoke(null)}
        onConfirm={async () => {
          if (!toRevoke) return;
          try {
            await api.revokeMcpConnection(toRevoke.id);
            toast.success("Zugriff entzogen");
          } catch (err) {
            toast.error(`Entziehen fehlgeschlagen: ${errorText(err)}`);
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
