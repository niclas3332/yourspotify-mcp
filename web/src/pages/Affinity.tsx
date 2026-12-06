import { useState, type ReactNode } from "react";
import { useNavigate } from "react-router";
import { HeartHandshake, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { CollaborativeMode } from "@/api/types";
import { IntervalSelector } from "@/components/IntervalSelector";
import { PageHeader } from "@/components/PageHeader";
import { Panel } from "@/components/Panel";
import { EmptyState, Spinner } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { useApp } from "@/context/app-context";
import { detailToQuery, type IntervalDetail } from "@/lib/intervals";
import { cn } from "@/lib/utils";

type AffinityType = "songs" | "albums" | "artists";

// Labels and texts: affinity namespace, modes.<mode> and types.<type>.
const MODES: CollaborativeMode[] = ["minima", "average"];

const TYPES: AffinityType[] = ["songs", "albums", "artists"];

function RadioCard({
  name,
  checked,
  onChange,
  label,
  children,
}: {
  name: string;
  checked: boolean;
  onChange: () => void;
  label: string;
  children?: ReactNode;
}) {
  return (
    <label
      className={cn(
        "has-[:focus-visible]:ring-ring flex cursor-pointer items-start gap-3 rounded-lg border px-4 py-3 transition-colors has-[:focus-visible]:ring-2",
        checked ? "border-primary bg-signal-soft" : "hover:bg-accent/60",
      )}
    >
      <input
        type="radio"
        name={name}
        checked={checked}
        onChange={onChange}
        className="accent-primary mt-1 size-4"
      />
      <span className="min-w-0">
        <span className="block font-medium">{label}</span>
        {children && (
          <span className="text-muted-foreground mt-0.5 block text-sm">
            {children}
          </span>
        )}
      </span>
    </label>
  );
}

export default function Affinity() {
  const { t } = useTranslation("affinity");
  const { user, prefs, accounts } = useApp();
  const navigate = useNavigate();
  const [others, setOthers] = useState<string[]>([]);
  const [mode, setMode] = useState<CollaborativeMode>("minima");
  const [type, setType] = useState<AffinityType>("songs");
  const [detail, setDetail] = useState<IntervalDetail>({
    type: "preset",
    name: "week",
  });

  const header = (
    <PageHeader
      title={t("title")}
      subtitle={t("subtitle")}
      showInterval={false}
    />
  );

  if (!prefs || !user) {
    return (
      <>
        {header}
        <Spinner className="py-8" />
      </>
    );
  }

  if (!prefs.allowAffinity) {
    return (
      <>
        {header}
        <Panel>
          <EmptyState
            icon={<HeartHandshake className="size-6" />}
            title={t("disabled.title")}
          >
            {t("disabled.text")}
          </EmptyState>
        </Panel>
      </>
    );
  }

  const toggle = (id: string, on: boolean) =>
    setOthers((list) => (on ? [...list, id] : list.filter((x) => x !== id)));

  const submit = () => {
    const params = new URLSearchParams({
      ids: others.join(","),
      ...detailToQuery(detail, "c"),
    });
    navigate(`/collaborative/top/${type}/${mode}?${params.toString()}`);
  };

  const otherAccounts = accounts.filter(
    (a) => a.id !== user._id && a.id !== user.id,
  );

  return (
    <>
      {header}
      <form
        className="grid gap-5 lg:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (others.length > 0) submit();
        }}
      >
        <Panel title={t("people.title")} description={t("people.description")}>
          <ul className="grid gap-1">
            <li className="flex items-center gap-3 rounded-lg px-2 py-2">
              <Checkbox id="aff-me" checked disabled />
              <Label htmlFor="aff-me" className="font-normal">
                {user.username}{" "}
                <span className="text-muted-foreground">{t("people.you")}</span>
              </Label>
            </li>
            {otherAccounts.map((a) => (
              <li
                key={a.id}
                className="hover:bg-accent/60 flex items-center gap-3 rounded-lg px-2 py-2"
              >
                <Checkbox
                  id={`aff-${a.id}`}
                  checked={others.includes(a.id)}
                  onCheckedChange={(v) => toggle(a.id, v === true)}
                />
                <Label
                  htmlFor={`aff-${a.id}`}
                  className="flex-1 cursor-pointer font-normal"
                >
                  {a.username}
                </Label>
              </li>
            ))}
          </ul>
          {otherAccounts.length === 0 && (
            <EmptyState
              icon={<Users className="size-6" />}
              title={t("noOthers.title")}
              className="mt-2"
            >
              {t("noOthers.text")}
            </EmptyState>
          )}
        </Panel>

        <div className="grid content-start gap-5">
          <Panel title={t("calculation")}>
            <fieldset className="grid gap-2">
              <legend className="mb-2 text-sm font-medium">{t("mode")}</legend>
              {MODES.map((m) => (
                <RadioCard
                  key={m}
                  name="mode"
                  checked={mode === m}
                  onChange={() => setMode(m)}
                  label={t(`modes.${m}.label`)}
                >
                  {t(`modes.${m}.text`)}
                </RadioCard>
              ))}
            </fieldset>
            <fieldset className="mt-5 grid gap-2">
              <legend className="mb-2 text-sm font-medium">
                {t("compareWhat")}
              </legend>
              <div className="grid grid-cols-3 gap-2">
                {TYPES.map((value) => (
                  <RadioCard
                    key={value}
                    name="type"
                    checked={type === value}
                    onChange={() => setType(value)}
                    label={t(`types.${value}`)}
                  />
                ))}
              </div>
            </fieldset>
            <div className="mt-5 grid gap-2">
              <span className="text-sm font-medium">{t("period")}</span>
              <IntervalSelector
                value={detail}
                onChange={setDetail}
                compact
                className="max-w-xs"
              />
            </div>
          </Panel>
          <div className="flex flex-wrap items-center justify-end gap-3">
            {others.length === 0 && (
              <span className="text-muted-foreground text-sm">
                {t("chooseFirst")}
              </span>
            )}
            <Button type="submit" disabled={others.length === 0}>
              <HeartHandshake className="mr-1.5 size-4" aria-hidden />
              {t("calculate")}
            </Button>
          </div>
        </div>
      </form>
    </>
  );
}
