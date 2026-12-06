import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { Sparkles } from "lucide-react";
import { api } from "@/api/endpoints";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { EmptyState, ErrorState, Spinner } from "@/components/States";
import { UploadZipButton } from "@/components/wrapped/UploadZipButton";
import { WrappedCard } from "@/components/wrapped/WrappedCard";

export default function Wrapped() {
  const { t } = useTranslation("wrapped");
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const q = useQuery({ queryKey: ["wrapped"], queryFn: api.wrappedList });

  return (
    <>
      <PageHeader
        title={t("list.title")}
        subtitle={t("list.subtitle")}
        showInterval={false}
        actions={
          <UploadZipButton
            label={t("list.uploadZip")}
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
            title={t("list.emptyTitle")}
            icon={<Sparkles className="size-5" aria-hidden />}
          >
            <p>{t("list.emptyText")}</p>
            <p className="mt-2">{t("list.emptyZip")}</p>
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
