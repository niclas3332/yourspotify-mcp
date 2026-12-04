import { api } from "@/api/endpoints";
import { ArtistDistributionChart } from "@/components/charts/ArtistDistributionChart";
import { BestArtistsList } from "@/components/charts/BestArtistsList";
import { BestOfHourChart } from "@/components/charts/BestOfHourChart";
import { IntervalLineCard } from "@/components/charts/IntervalLineCard";
import { ListeningByHour } from "@/components/home/ListeningByHour";
import { PageHeader } from "@/components/PageHeader";
import { formatNumber } from "@/lib/format";
import { formatFractionalYear, msToMinutes } from "@/lib/stats";

const twoDecimals = new Intl.NumberFormat("de-DE", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

export default function AllStats() {
  return (
    <>
      <PageHeader
        title="Alle Statistiken"
        subtitle="Alles über dein Hören im gewählten Zeitraum"
      />
      <div className="grid gap-4 lg:grid-cols-2 lg:gap-5">
        <BestArtistsList className="lg:row-span-2" />
        <ListeningByHour />
        <ArtistDistributionChart />
        <BestOfHourChart className="lg:col-span-2" />
        <IntervalLineCard
          title="Songs gehört"
          description="Anzahl Songs je Zeitabschnitt"
          queryKey="songs-per"
          fetch={(i) => api.songsPer(i.start, i.end, i.timesplit)}
          value={(r) => r.count}
          valueFormat={formatNumber}
          valueLabel="Songs"
        />
        <IntervalLineCard
          title="Zeit gehört"
          description="Minuten je Zeitabschnitt"
          queryKey="time-per"
          fetch={(i) => api.timePer(i.start, i.end, i.timesplit)}
          value={(r) => msToMinutes(r.count)}
          valueFormat={formatNumber}
          valueLabel="Minuten"
        />
        <IntervalLineCard
          title="Verschiedene Artists"
          description="Anzahl verschiedener Artists je Zeitabschnitt"
          queryKey="different-artists-per"
          fetch={(i) => api.differentArtistsPer(i.start, i.end, i.timesplit)}
          value={(r) => r.differents}
          valueFormat={formatNumber}
          valueLabel="Artists"
        />
        <IntervalLineCard
          title="Ø Erscheinungsjahr der Alben"
          description="Wie alt die Musik ist, die du hörst"
          queryKey="album-date-ratio"
          fetch={(i) => api.albumDateRatio(i.start, i.end, i.timesplit)}
          value={(r) => (r.count > 0 ? r.totalYear : null)}
          valueFormat={formatFractionalYear}
          valueLabel="im Schnitt erschienen"
          yFormat={(v) => String(Math.floor(v))}
          domain={["auto", "auto"]}
          doNotFill
        />
        <IntervalLineCard
          title="Ø Artists pro Song"
          description="Wie viele Artists im Schnitt an einem Song beteiligt sind"
          queryKey="feat-ratio"
          fetch={(i) => api.featRatio(i.start, i.end, i.timesplit)}
          value={(r) => (r.count > 0 ? r.average : null)}
          valueFormat={(v) => twoDecimals.format(v)}
          valueLabel="Artists pro Song"
          yFormat={(v) => twoDecimals.format(v)}
          doNotFill
          className="lg:col-span-2"
        />
      </div>
    </>
  );
}
