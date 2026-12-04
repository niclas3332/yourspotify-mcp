import { useEffect } from "react";
import { Link } from "react-router";
import { Logo } from "@/components/layout/Logo";
import { Button } from "@/components/ui/button";

export default function RegistrationsDisabled() {
  useEffect(() => {
    document.title = "Registrierung geschlossen – Your Spotify";
  }, []);
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-6 px-6">
      <Logo />
      <h1 className="display text-4xl font-bold">
        Neue Konten sind gerade nicht erlaubt
      </h1>
      <p className="text-muted-foreground text-lg leading-relaxed">
        Auf diesem Server kann sich im Moment niemand neu registrieren. Ein
        Admin kann Registrierungen unter Einstellungen → Admin wieder erlauben.
        Wenn du schon ein Konto hast, melde dich mit demselben Spotify-Konto an.
      </p>
      <div>
        <Button asChild variant="outline">
          <Link to="/login">Zur Anmeldung</Link>
        </Button>
      </div>
    </main>
  );
}
