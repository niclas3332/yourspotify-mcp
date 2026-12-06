import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { EmptyState, ErrorState, Spinner } from "../States";
import { InfiniteSentinel } from "../InfiniteSentinel";
import { Panel } from "../Panel";

interface Props {
  title: string;
  actions?: ReactNode;
  isLoading: boolean;
  error: unknown;
  retry: () => void;
  isEmpty: boolean;
  emptyTitle: string;
  hasMore: boolean;
  isFetchingMore: boolean;
  loadMore: () => void;
  children: ReactNode;
}

/** Panel with loading/error/empty states and infinite loading for top lists. */
export function TopListShell({
  title,
  actions,
  isLoading,
  error,
  retry,
  isEmpty,
  emptyTitle,
  hasMore,
  isFetchingMore,
  loadMore,
  children,
}: Props) {
  const { t } = useTranslation("stats");
  return (
    <Panel title={title} actions={actions} bodyClassName="px-2 sm:px-3">
      {isLoading ? (
        <Spinner className="px-3 py-8" />
      ) : error && isEmpty ? (
        <div className="px-3">
          <ErrorState error={error} retry={retry} />
        </div>
      ) : isEmpty ? (
        <EmptyState className="px-3" title={emptyTitle}>
          {t("topList.empty")}
        </EmptyState>
      ) : (
        <>
          {children}
          <InfiniteSentinel
            onVisible={loadMore}
            loading={isFetchingMore}
            hasMore={hasMore}
          />
        </>
      )}
    </Panel>
  );
}
