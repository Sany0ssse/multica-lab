"use client";

import { useId, useState } from "react";
import { age, open, type Summary, type TeamData } from "@multica/core/team-insights";
import { cn } from "@multica/ui/lib/utils";
import { addDaysIso } from "../runtimes/utils";

export type Translate = (en: string, ua: string) => string;
export type ChartPick = (metric: "activity" | "done" | "age", range: string) => void;

export const bands = [
  { start: 0, label: "0–3", color: "text-brand" },
  { start: 4, label: "4–7", color: "text-chart-3" },
  { start: 8, label: "8–14", color: "text-warning" },
  { start: 15, label: "15+", color: "text-destructive" },
];

export function bandFor(days: number) {
  return bands.findLast((band) => days >= band.start)?.label ?? "";
}

type Props = {
  data: TeamData;
  summary: Summary;
  t: Translate;
  pick: ChartPick;
  date: (value: string) => string;
};

function AgeBreakdown({ data, summary, t, pick }: Props) {
  const values = summary.issues.filter(open).map((issue) => bandFor(age(issue, data.today)));
  const portions = bands.map((band) => {
    const count = values.filter((v) => v === band.label).length;
    return { ...band, count, share: values.length ? count / values.length * 100 : 0 };
  });
  const gap = portions.filter((p) => p.count > 0).length > 1 ? 0.9 : 0;
  return (
    <section className="flex min-w-0 flex-col gap-3 p-5">
      <h3 className="font-semibold">{t("Age of open issues", "Вік відкритих завдань")}</h3>
      <div className="flex flex-1 flex-wrap items-center justify-evenly gap-4">
        <button type="button" className="relative grid size-32 shrink-0 place-items-center rounded-lg focus-visible:outline-ring"
          aria-label={t("Inspect all open issues by age", "Усі відкриті завдання за віком")}
          onClick={() => pick("age", "")}>
          <svg aria-hidden className="absolute inset-0 size-full -rotate-90" viewBox="0 0 120 120">
            <circle className="text-muted" cx="60" cy="60" r="52" stroke="currentColor" strokeWidth="12" fill="none" />
            {portions.map((part, i) => part.share > 0 && (
              <circle key={part.label} className={part.color} cx="60" cy="60" r="52" fill="none"
                stroke="currentColor" strokeWidth="12" pathLength="100"
                strokeDashoffset={-portions.slice(0, i).reduce((sum, p) => sum + p.share, 0)}
                strokeDasharray={Math.max(part.share - gap, part.share / 2) + " 100"} />
            ))}
          </svg>
          <span>
            <strong className="block text-display-sm font-semibold tabular-nums">{summary.totals.age ?? "—"}</strong>
            <span className="block text-caption text-muted-foreground">{t("Median days", "Днів, медіана")}</span>
          </span>
        </button>
        <div className="min-w-28 flex-1">
          {portions.map(({label, count, color}) => (
            <button type="button" key={label} onClick={() => pick("age", label)}
              className="flex min-h-8 w-full items-center gap-2 rounded-md px-1 text-label tabular-nums hover:bg-muted focus-visible:outline-ring">
              <span className={cn("size-2 rounded-full bg-current", color)} />
              <span className="text-muted-foreground">{label} {t("days", "дн.")}</span>
              <span className="ml-auto font-medium">{count}</span>
            </button>
          ))}
        </div>
      </div>
    </section>
  );
}

function Trend({ summary, data, pick, date, t }: Props) {
  const id = useId();
  const [mode, setMode] = useState<"progress" | "daily" | "activity">("progress");
  const [hover, setHover] = useState<number | null>(null);
  const cumulative = mode === "progress";
  const activity = mode === "activity";
  const compare = !activity && !!data.previous;
  const stride = Math.ceil(summary.daily.length / 45);
  const points: Array<{from: string; to: string; value: number; prior: number; daily: number}> = [];
  for (let i = 0; i < summary.daily.length; i += stride) {
    const bucket = summary.daily.slice(i, i + stride);
    const prior = bucket.reduce((sum, d) => sum + d.previous, 0);
    const daily = bucket.reduce((sum, d) => sum + (activity ? d.activity : d.done), 0);
    points.push({
      from: bucket[0]!.day, to: bucket.at(-1)!.day, daily,
      value: daily + (cumulative ? points.at(-1)?.value ?? 0 : 0),
      prior: prior + (cumulative ? points.at(-1)?.prior ?? 0 : 0),
    });
  }
  const max = Math.max(1, ...points.flatMap((p) => compare ? [p.prior, p.value] : [p.value]));
  const unit = Math.pow(10, Math.floor(Math.log10(max)));
  const step = Math.max(1, Math.ceil(max / 4 / unit * 10) * unit / 10);
  const scale = 4 * step;
  const pos = (i: number) => (i + 0.5) * 100 / points.length;
  const y = (value: number) => 100 - 100 * value / scale;
  const line = (key: "value" | "prior") =>
    "M0 100 " + points.map((p, i) => "L" + pos(i) + " " + y(p[key])).join(" ") +
    " L100 " + y(points.at(-1)?.[key] ?? 0);
  const selected = hover === null ? null : points[hover];
  const options = [
    ["progress", t("Total", "Разом")], ["daily", t("Pace", "Темп")], ["activity", t("Activity", "Активність")],
  ] as const;
  const label = activity ? t("Activity", "Активність") : t("Completed", "Виконано");
  const range = (p: typeof points[number]) => date(p.from) + (p.from !== p.to ? " – " + date(p.to) : "");
  return (
    <section className="min-w-0 p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">{t("Team activity", "Динаміка роботи")}</h3>
        <div className="flex items-center rounded-lg bg-muted p-0.5">
          {options.map(([value, name]) => (
            <button type="button" aria-pressed={value === mode} key={value} onClick={() => setMode(value)}
              className={cn("rounded-md px-2 py-1 text-caption font-medium focus-visible:outline-ring",
                mode === value ? "bg-surface text-foreground shadow-surface" : "text-muted-foreground hover:text-foreground")}>
              {name}
            </button>
          ))}
        </div>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-caption text-muted-foreground">
        <span className="inline-flex items-center gap-1.5"><span className="size-2 rounded-full bg-brand" />
          {label} · {activity ? summary.totals.activity : summary.totals.done}
        </span>
        {compare && <span className="inline-flex items-center gap-1.5">
          <span className="w-4 border-t-2 border-dashed border-muted-foreground" />
          {t("Previous period", "Попередній період")} · {summary.totals.previous}
        </span>}
      </div>
      <div className="relative mb-5 ml-8 mr-1 mt-5 h-32">
        {[0,1,2,3,4].map((n) => (
          <div key={n} className="absolute w-full border-t border-dashed border-border" style={{bottom: n * 25 + "%"}}>
            <span className="absolute right-full top-0 -translate-y-1/2 pr-2 text-caption tabular-nums text-muted-foreground">{n * step}</span>
          </div>
        ))}
        <svg aria-hidden className="absolute inset-0 size-full overflow-visible text-brand" viewBox="0 0 100 100" preserveAspectRatio="none">
          <defs>
            <linearGradient id={id} x1="0%" x2="0%" y1="0%" y2="100%">
              <stop offset="0%" stopColor="currentColor" stopOpacity="0.28" />
              <stop offset="100%" stopColor="currentColor" stopOpacity="0.02" />
            </linearGradient>
          </defs>
          {cumulative && <path d={line("value") + " L100 100 Z"} fill={"url(#" + id + ")"} />}
          {compare && <path className="text-muted-foreground/75" d={line("prior")} fill="none" stroke="currentColor"
            strokeWidth="1.5" strokeDasharray="4 4" vectorEffect="non-scaling-stroke" />}
          {cumulative && <path d={line("value")} fill="none" stroke="currentColor" strokeLinejoin="round" strokeWidth="2.5" vectorEffect="non-scaling-stroke" />}
        </svg>
        <div className="absolute inset-0 flex" onMouseLeave={() => setHover(null)}>
          {points.map((p, i) => (
            <button type="button" key={p.from} aria-label={[range(p),label,p.daily].join(" · ")}
              onFocus={() => setHover(i)} onBlur={() => setHover(null)} onMouseEnter={() => setHover(i)}
              onClick={() => pick(activity ? "activity" : "done", p.from + "/" + p.to)}
              className="relative flex min-w-0 flex-1 items-end justify-center hover:bg-brand/5 focus-visible:outline-ring">
              {!cumulative && p.value > 0 && <span className="w-2/3 max-w-10 rounded-t-sm bg-brand" style={{height: 100 - y(p.value) + "%"}} />}
              {cumulative && (hover === i || i === points.length-1) && <span className="absolute size-2.5 translate-y-1/2 rounded-full border-2 border-background bg-brand"
                style={{bottom: 100-y(p.value)+"%"}} />}
            </button>
          ))}
        </div>
        {selected && hover !== null && <div className="pointer-events-none absolute top-0 z-10 rounded-lg border bg-popover px-3 py-2 text-label text-popover-foreground shadow-tooltip"
          style={hover < points.length/2 ? {left: Math.min(pos(hover) + 2, 45) + "%"} : {right: Math.min(102 - pos(hover), 45) + "%"}}>
          <strong>{range(selected)} · {selected.daily}</strong>
          {cumulative && <p>{t("Total", "Разом")} · {selected.value}</p>}
          {compare && <p className="text-muted-foreground">{date(addDaysIso(data.previous, hover * stride))} · {selected.prior}</p>}
        </div>}
        <div className="absolute inset-x-0 top-full flex justify-between pt-2 text-caption text-muted-foreground">
          {points.filter((_, n) => n === 0 || n === points.length - 1 ||
            (points.length > 5 && [1,2,3].some((i) => n === Math.round(i*(points.length-1)/4)))
          ).map((p, i, shown) => (
            <span key={p.from} className={cn(i % 2 && i !== shown.length - 1 && "hidden @md:inline")}>
              {date(i === shown.length - 1 ? p.to : p.from)}
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}

export function AnalyticsCharts(props: Props) {
  return <div className="grid divide-y rounded-xl border border-border bg-card @min-[810px]:grid-cols-[minmax(0,1.9fr)_minmax(310px,1fr)] @min-[810px]:divide-x @min-[810px]:divide-y-0">
    <Trend {...props} />
    <AgeBreakdown {...props} />
  </div>;
}
