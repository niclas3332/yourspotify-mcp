import type { ReactNode } from "react";
import { useEffect } from "react";

interface Props {
  /** Small label above the name, e.g. "Artist". */
  kind: string;
  name: string;
  media: ReactNode;
  meta?: ReactNode;
  actions?: ReactNode;
}

/** Big header of the artist/album/song pages. Sets the document title. */
export function EntityHeader({ kind, name, media, meta, actions }: Props) {
  useEffect(() => {
    document.title = `${name} – Your Spotify`;
  }, [name]);
  return (
    <header className="flex flex-col gap-5 pb-6 sm:flex-row sm:items-end">
      <div className="shrink-0">{media}</div>
      <div className="min-w-0 flex-1">
        <p className="text-muted-foreground text-sm font-medium">{kind}</p>
        <h1 className="display text-3xl leading-tight font-bold break-words sm:text-5xl">
          {name}
        </h1>
        {meta && (
          <div className="text-muted-foreground mt-2 text-sm">{meta}</div>
        )}
      </div>
      {actions && <div className="flex shrink-0 gap-2">{actions}</div>}
    </header>
  );
}
