import { useState, type ReactNode } from "react";
import { useNavigate } from "react-router";
import { HeartHandshake, Users } from "lucide-react";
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

const MODES: { value: CollaborativeMode; label: string; text: string }[] = [
  {
    value: "minima",
    label: "Minima",
    text: "Zählt für jeden Eintrag den kleinsten Anteil unter allen Personen. Oben steht, was alle gleichermaßen gern hören.",
  },
  {
    value: "average",
    label: "Durchschnitt",
    text: "Zählt den Durchschnitt der Anteile. Ein Eintrag kann oben stehen, wenn eine Person ihn sehr oft und die anderen ihn selten hören.",
  },
];

const TYPES: { value: AffinityType; label: string }[] = [
  { value: "songs", label: "Songs" },
  { value: "albums", label: "Alben" },
  { value: "artists", label: "Artists" },
];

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
      title="Affinität"
      subtitle="Finde heraus, welche Musik du mit anderen Personen dieser Instanz gemeinsam hast."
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
            title="Affinität ist ausgeschaltet"
          >
            Die Affinität vergleicht die Hördaten mehrerer Personen. Deshalb
            muss ein Admin sie zuerst erlauben, unter Einstellungen, Bereich
            Admin.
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
        <Panel
          title="Personen"
          description="Wähle mindestens eine weitere Person aus."
        >
          <ul className="grid gap-1">
            <li className="flex items-center gap-3 rounded-lg px-2 py-2">
              <Checkbox id="aff-me" checked disabled />
              <Label htmlFor="aff-me" className="font-normal">
                {user.username}{" "}
                <span className="text-muted-foreground">(du)</span>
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
              title="Keine weiteren Personen"
              className="mt-2"
            >
              Auf dieser Instanz gibt es noch keine anderen Konten.
            </EmptyState>
          )}
        </Panel>

        <div className="grid content-start gap-5">
          <Panel title="Berechnung">
            <fieldset className="grid gap-2">
              <legend className="mb-2 text-sm font-medium">Modus</legend>
              {MODES.map((m) => (
                <RadioCard
                  key={m.value}
                  name="mode"
                  checked={mode === m.value}
                  onChange={() => setMode(m.value)}
                  label={m.label}
                >
                  {m.text}
                </RadioCard>
              ))}
            </fieldset>
            <fieldset className="mt-5 grid gap-2">
              <legend className="mb-2 text-sm font-medium">
                Was soll verglichen werden?
              </legend>
              <div className="grid grid-cols-3 gap-2">
                {TYPES.map((t) => (
                  <RadioCard
                    key={t.value}
                    name="type"
                    checked={type === t.value}
                    onChange={() => setType(t.value)}
                    label={t.label}
                  />
                ))}
              </div>
            </fieldset>
            <div className="mt-5 grid gap-2">
              <span className="text-sm font-medium">Zeitraum</span>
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
                Wähle zuerst eine Person aus.
              </span>
            )}
            <Button type="submit" disabled={others.length === 0}>
              <HeartHandshake className="mr-1.5 size-4" aria-hidden />
              Affinität berechnen
            </Button>
          </div>
        </div>
      </form>
    </>
  );
}
