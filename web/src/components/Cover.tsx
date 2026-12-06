import { useState } from "react";
import { Disc3, Mic2, Play } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { SpotifyImage } from "@/api/types";
import { pickImage } from "@/lib/format";
import { cn } from "@/lib/utils";
import { usePlay } from "@/hooks/use-play";
import { useApp } from "@/context/app-context";

interface CoverProps {
  images: SpotifyImage[] | null | undefined;
  size: number;
  /** artist = round */
  kind?: "album" | "artist";
  alt?: string;
  className?: string;
}

/** Album cover (square, small radius) or artist photo (round), with a fallback. */
export function Cover({
  images,
  size,
  kind = "album",
  alt = "",
  className,
}: CoverProps) {
  const [failed, setFailed] = useState(false);
  const src = pickImage(images, size);
  const shape = kind === "artist" ? "rounded-full" : "rounded-[6px]";
  if (!src || failed) {
    const Icon = kind === "artist" ? Mic2 : Disc3;
    return (
      <span
        role={alt ? "img" : undefined}
        aria-label={alt || undefined}
        className={cn(
          "bg-muted text-muted-foreground inline-flex shrink-0 items-center justify-center",
          shape,
          className,
        )}
        style={{ width: size, height: size }}
      >
        <Icon style={{ width: size * 0.42, height: size * 0.42 }} aria-hidden />
      </span>
    );
  }
  return (
    <img
      src={src}
      alt={alt}
      width={size}
      height={size}
      loading="lazy"
      decoding="async"
      onError={() => setFailed(true)}
      className={cn("bg-muted shrink-0 object-cover", shape, className)}
      style={{ width: size, height: size }}
    />
  );
}

interface PlayCoverProps extends CoverProps {
  /** track id, or artist id with kind "artist" (plays the artist) */
  trackId: string;
  trackName?: string;
}

/** Cover with a play button (POST /api/spotify/play). Guests only see the cover. */
export function PlayCover({
  trackId,
  trackName,
  size,
  className,
  kind = "album",
  ...rest
}: PlayCoverProps) {
  const { t } = useTranslation("components");
  const play = usePlay();
  const { guest } = useApp();
  if (guest)
    return <Cover size={size} className={className} kind={kind} {...rest} />;
  return (
    <span
      className={cn("group/cover relative inline-flex shrink-0", className)}
      style={{ width: size, height: size }}
    >
      <Cover size={size} kind={kind} {...rest} />
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          void play(trackId, trackName, kind === "artist" ? "artist" : "track");
        }}
        onContextMenu={(e) => e.stopPropagation()}
        aria-label={
          trackName
            ? t("cover.playTrack", { name: trackName })
            : t("cover.play")
        }
        className={cn(
          "absolute inset-0 flex items-center justify-center bg-black/55 text-white opacity-0 transition-opacity group-hover/cover:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:bg-black/25 [@media(hover:none)]:opacity-100",
          kind === "artist" ? "rounded-full" : "rounded-[6px]",
        )}
      >
        <Play className="size-[45%] max-h-5 max-w-5 fill-current" aria-hidden />
      </button>
    </span>
  );
}
