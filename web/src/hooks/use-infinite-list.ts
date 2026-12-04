import { useInfiniteQuery, type QueryKey } from "@tanstack/react-query";
import { useMemo } from "react";
import { PAGE_SIZE } from "@/api/endpoints";

/**
 * Offset-paged list (20 per page). A page shorter than PAGE_SIZE ends the
 * list, as in your_spotify's useInfiniteScroll.
 */
export function useInfiniteList<T>(
  queryKey: QueryKey,
  fetchPage: (offset: number) => Promise<T[]>,
  enabled = true,
) {
  const query = useInfiniteQuery({
    queryKey,
    enabled,
    initialPageParam: 0,
    queryFn: ({ pageParam }) => fetchPage(pageParam),
    getNextPageParam: (last, pages) =>
      last.length < PAGE_SIZE ? undefined : pages.length * PAGE_SIZE,
  });
  const items = useMemo(() => query.data?.pages.flat() ?? [], [query.data]);
  return {
    items,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: query.refetch,
    hasMore: Boolean(query.hasNextPage),
    isFetchingMore: query.isFetchingNextPage,
    loadMore: () => {
      if (query.hasNextPage && !query.isFetchingNextPage)
        void query.fetchNextPage();
    },
  };
}
