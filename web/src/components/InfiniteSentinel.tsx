import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Spinner } from "./States";

/** Calls onVisible when scrolled into view (infinite lists). */
export function InfiniteSentinel({
  onVisible,
  loading,
  hasMore,
}: {
  onVisible: () => void;
  loading: boolean;
  hasMore: boolean;
}) {
  const { t } = useTranslation("components");
  const ref = useRef<HTMLDivElement>(null);
  const cb = useRef(onVisible);
  useEffect(() => {
    cb.current = onVisible;
  });

  // Re-created after each page load: a new observer reports at once if the
  // sentinel is still visible (short pages on tall screens keep loading).
  useEffect(() => {
    const el = ref.current;
    if (!el || !hasMore || loading) return;
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) cb.current();
      },
      { rootMargin: "400px 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [hasMore, loading]);

  if (!hasMore) return null;
  return (
    <div ref={ref} className="flex justify-center py-4">
      {loading ? (
        <Spinner />
      ) : (
        <button
          type="button"
          className="text-muted-foreground text-sm underline underline-offset-4"
          onClick={onVisible}
        >
          {t("infiniteSentinel.loadMore")}
        </button>
      )}
    </div>
  );
}
