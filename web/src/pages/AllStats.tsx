import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { ArtistDistributionChart } from "@/components/charts/ArtistDistributionChart";
import { BestArtistsList } from "@/components/charts/BestArtistsList";
import { BestOfHourChart } from "@/components/charts/BestOfHourChart";
import { IntervalLineCard } from "@/components/charts/IntervalLineCard";
import { ListeningByHour } from "@/components/home/ListeningByHour";
import { PageHeader } from "@/components/PageHeader";
import { formatNumber, numberLocale } from "@/lib/format";
import { formatFractionalYear, msToMinutes } from "@/lib/stats";

export default function AllStats() {
  const { t } = useTranslation("home");
  const twoDecimals = new Intl.NumberFormat(numberLocale(), {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  return (
    <>
      <PageHeader
        title={t("allStats.title")}
        subtitle={t("allStats.subtitle")}
      />
      <div className="grid gap-4 lg:grid-cols-2 lg:gap-5">
        <BestArtistsList className="lg:row-span-2" />
        <ListeningByHour />
        <ArtistDistributionChart />
        <BestOfHourChart className="lg:col-span-2" />
        <IntervalLineCard
          title={t("allStats.songs.title")}
          description={t("allStats.songs.description")}
          queryKey="songs-per"
          fetch={(i) => api.songsPer(i.start, i.end, i.timesplit)}
          value={(r) => r.count}
          valueFormat={formatNumber}
          valueLabel={t("allStats.songs.valueLabel")}
        />
        <IntervalLineCard
          title={t("allStats.time.title")}
          description={t("allStats.time.description")}
          queryKey="time-per"
          fetch={(i) => api.timePer(i.start, i.end, i.timesplit)}
          value={(r) => msToMinutes(r.count)}
          valueFormat={formatNumber}
          valueLabel={t("allStats.time.valueLabel")}
        />
        <IntervalLineCard
          title={t("allStats.differentArtists.title")}
          description={t("allStats.differentArtists.description")}
          queryKey="different-artists-per"
          fetch={(i) => api.differentArtistsPer(i.start, i.end, i.timesplit)}
          value={(r) => r.differents}
          valueFormat={formatNumber}
          valueLabel={t("allStats.differentArtists.valueLabel")}
        />
        <IntervalLineCard
          title={t("allStats.albumYear.title")}
          description={t("allStats.albumYear.description")}
          queryKey="album-date-ratio"
          fetch={(i) => api.albumDateRatio(i.start, i.end, i.timesplit)}
          value={(r) => (r.count > 0 ? r.totalYear : null)}
          valueFormat={formatFractionalYear}
          valueLabel={t("allStats.albumYear.valueLabel")}
          yFormat={(v) => String(Math.floor(v))}
          domain={["auto", "auto"]}
          doNotFill
        />
        <IntervalLineCard
          title={t("allStats.artistsPerSong.title")}
          description={t("allStats.artistsPerSong.description")}
          queryKey="feat-ratio"
          fetch={(i) => api.featRatio(i.start, i.end, i.timesplit)}
          value={(r) => (r.count > 0 ? r.average : null)}
          valueFormat={(v) => twoDecimals.format(v)}
          valueLabel={t("allStats.artistsPerSong.valueLabel")}
          yFormat={(v) => twoDecimals.format(v)}
          doNotFill
          className="lg:col-span-2"
        />
      </div>
    </>
  );
}
