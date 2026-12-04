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
  const { user, guest } = useApp();
  const name = user?.username;
  return (
    <>
      <PageHeader
        title={
          name
            ? guest
              ? `Statistiken von ${name}`
              : `Hallo, ${name}`
            : "Start"
        }
        documentTitle="Start"
        subtitle={
          guest
            ? "Was im gewählten Zeitraum gehört wurde"
            : "So hast du im gewählten Zeitraum gehört"
        }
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
            title="Zeitverlauf"
            description="Minuten gehört je Zeitabschnitt"
            queryKey="time-per"
            fetch={(i) => api.timePer(i.start, i.end, i.timesplit)}
            value={(r) => msToMinutes(r.count)}
            valueFormat={formatNumber}
            valueLabel="Minuten"
          />
          <ListeningByHour />
        </div>
        <History />
      </div>
    </>
  );
}
