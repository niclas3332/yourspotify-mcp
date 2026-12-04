import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { Sparkles } from "lucide-react";
import { api } from "@/api/endpoints";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { UploadZipButton } from "@/components/wrapped/UploadZipButton";
import { WrappedCard } from "@/components/wrapped/WrappedCard";

export default function Wrapped() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const q = useQuery({ queryKey: ["wrapped"], queryFn: api.wrappedList });

  return (
    <>
      <PageHeader
        title="Wrapped"
        subtitle="Rückblicke auf dein Hören, gebaut von einer KI über den MCP-Server. Jeden kannst du einzeln teilen."
        showInterval={false}
        actions={
          <UploadZipButton
            label="ZIP hochladen"
            onDone={(entry) => {
              void queryClient.invalidateQueries({ queryKey: ["wrapped"] });
              navigate(`/wrapped/${encodeURIComponent(entry.id)}`);
            }}
          />
        }
      />
      {q.isLoading && <Spinner className="py-6" />}
      {q.isError && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {q.data && q.data.length === 0 && (
        <Panel>
          <EmptyState
            title="Noch kein Wrapped"
            icon={<Sparkles className="size-5" aria-hidden />}
          >
            <p>
              Verbinde Claude oder ChatGPT mit dem MCP-Server (Einstellungen →
              MCP) und schreib zum Beispiel: „Bau mir ein Spotify Wrapped für
              2026 und speichere es.“ Die KI wertet deine Daten aus, baut eine
              eigene Seite und legt sie hier ab.
            </p>
            <p className="mt-2">
              Du kannst auch eine fertige Seite als ZIP hochladen (index.html
              plus Skripte, Bilder, SVGs).
            </p>
          </EmptyState>
        </Panel>
      )}
      {q.data && q.data.length > 0 && (
        <ul className="grid gap-4 sm:grid-cols-2 lg:gap-5 xl:grid-cols-3">
          {q.data.map((w) => (
            <li key={w.id} className="flex">
              <WrappedCard entry={w} />
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
