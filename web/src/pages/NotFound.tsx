import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { PageHeader } from "@/components/PageHeader";
import { Button } from "@/components/ui/button";

export default function NotFound() {
  const { t } = useTranslation("layout");
  return (
    <>
      <PageHeader
        title={t("notFound.title")}
        showInterval={false}
        subtitle={t("notFound.subtitle")}
      />
      <Button asChild>
        <Link to="/">{t("notFound.home")}</Link>
      </Button>
    </>
  );
}
