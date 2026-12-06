import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { IntervalLineCard } from "@/components/charts/IntervalLineCard";
import { History } from "@/components/History";
import { BestArtistCard, BestSongCard } from "@/components/home/BestCards";
import { LatestWrapped } from "@/components/home/LatestWrapped";
import { ListeningByHour } from "@/components/home/ListeningByHour";
import {
  ArtistsListenedTile,
  SongsListenedTile,
  TimeListenedTile,
} from "@/components/home/StatTiles";
import { PageHeader } from "@/components/PageHeader";
import { useApp } from "@/context/app-context";
import { formatNumber } from "@/lib/format";
import { msToMinutes } from "@/lib/stats";

export default function Home() {
  const { t } = useTranslation("home");
  const { user, guest } = useApp();
  const name = user?.username;
  return (
    <>
      <PageHeader
        title={
          name
            ? guest
              ? t("page.guestTitle", { name })
              : t("page.greeting", { name })
            : t("page.title")
        }
        documentTitle={t("page.title")}
        subtitle={guest ? t("page.subtitleGuest") : t("page.subtitle")}
      />
      <div className="grid gap-4 lg:gap-5">
        {!guest && <LatestWrapped />}
        <div className="grid gap-4 sm:grid-cols-3 lg:gap-5">
          <SongsListenedTile />
          <TimeListenedTile />
          <ArtistsListenedTile />
        </div>
        <div className="grid gap-4 md:grid-cols-2 lg:gap-5">
          <BestArtistCard />
          <BestSongCard />
        </div>
        <div className="grid gap-4 lg:grid-cols-2 lg:gap-5">
          <IntervalLineCard
            title={t("page.timeline.title")}
            description={t("page.timeline.description")}
            queryKey="time-per"
            fetch={(i) => api.timePer(i.start, i.end, i.timesplit)}
            value={(r) => msToMinutes(r.count)}
            valueFormat={formatNumber}
            valueLabel={t("page.timeline.valueLabel")}
          />
          <ListeningByHour />
        </div>
        <History />
      </div>
    </>
  );
}
