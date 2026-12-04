import { Link } from "react-router";
import { PageHeader } from "@/components/PageHeader";
import { Button } from "@/components/ui/button";

export default function NotFound() {
  return (
    <>
      <PageHeader
        title="Seite nicht gefunden"
        showInterval={false}
        subtitle="Diese Adresse gibt es in Your Spotify nicht."
      />
      <Button asChild>
        <Link to="/">Zur Startseite</Link>
      </Button>
    </>
  );
}
