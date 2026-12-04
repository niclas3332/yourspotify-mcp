import {
  keepPreviousData,
  useQuery,
  type QueryKey,
} from "@tanstack/react-query";
import { useApp } from "@/context/app-context";
import { intervalKey, type Interval } from "@/lib/intervals";

/**
 * Query bound to the global interval. While a new interval loads, the
 * previous data stays visible (stale = true) instead of a skeleton.
 */
export function useIntervalQuery<T>(
  key: QueryKey,
  fn: (interval: Interval) => Promise<T>,
  enabled = true,
) {
  const { interval, user } = useApp();
  const q = useQuery({
    queryKey: [...key, intervalKey(interval), user?.settings.metricUsed],
    queryFn: () => fn(interval),
    placeholderData: keepPreviousData,
    enabled,
  });
  return {
    data: q.data,
    isLoading: q.isLoading,
    error: q.error,
    refetch: () => void q.refetch(),
    stale: q.isPlaceholderData,
    interval,
  };
}
