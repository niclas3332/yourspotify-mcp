import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Logo } from "@/components/layout/Logo";
import { Button } from "@/components/ui/button";

export default function RegistrationsDisabled() {
  const { t } = useTranslation("layout");
  useEffect(() => {
    document.title = t("registrationsDisabled.documentTitle");
  }, [t]);
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-6 px-6">
      <Logo />
      <h1 className="display text-4xl font-bold">
        {t("registrationsDisabled.title")}
      </h1>
      <p className="text-muted-foreground text-lg leading-relaxed">
        {t("registrationsDisabled.text")}
      </p>
      <div>
        <Button asChild variant="outline">
          <Link to="/login">{t("registrationsDisabled.toLogin")}</Link>
        </Button>
      </div>
    </main>
  );
}
