"use client";

import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useAuthStore } from "@multica/core/auth";
import { distance, fetchTeam, summarize, type Metric, type Selection, type TeamData } from "@multica/core/team-insights";
import {
  Activity, CalendarDays, ChevronDown, CircleAlert, CircleCheck, CircleDot,
  Clock3, FileText, Layers3, RefreshCw, Users,
} from "@multica/ui/icons";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@multica/ui/components/ui/popover";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@multica/ui/components/ui/select";
import { Skeleton } from "@multica/ui/components/ui/skeleton";
import { cn } from "@multica/ui/lib/utils";
import { todayIso, addDaysIso } from "../runtimes/utils";
import { AnalyticsCharts, type Translate } from "./analytics-charts";
import { Comparison, labels } from "./comparison";
import { Report, type Detail } from "./report";

type Filters = { options: Array<{ value: string; label: string }>; value: string; set: (value: string) => void; people?: boolean };

function Filter({ options, value, set, people }: Filters) {
  const Icon = people ? Users : Layers3;
  return <Select items={options} value={value} onValueChange={(v) => set(v ?? "")}>
    <SelectTrigger aria-label={options[0]?.label} className="h-8 max-w-full gap-2 text-label">
      <Icon aria-hidden className="size-3.5 text-muted-foreground" />
      <SelectValue className="max-w-40 truncate" />
    </SelectTrigger>
    <SelectContent>
      {options.map((option) => <SelectItem key={option.value} value={option.value}>{option.label}</SelectItem>)}
    </SelectContent>
  </Select>;
}

function Dates({ selection, maxDays, today, t, date, apply }: {
  selection: Selection; maxDays: number | null; today: string;
  t: Translate; date: (value: string) => string; apply: (next: Selection) => void;
}) {
  const [open, setOpen] = useState(false);
  const [from, setFrom] = useState(selection.from);
  const [to, setTo] = useState(selection.to);
  const floor = maxDays ? addDaysIso(today, 1-maxDays) : undefined;
  const valid = !!from && !!to && from <= to && to <= today && (!floor || from >= floor) && distance(from,to) <= 365;
  const label = date(selection.from) + " – " + date(selection.to);
  return <Popover open={open} onOpenChange={setOpen}>
    <PopoverTrigger render={<Button type="button" size="sm" variant="outline" />}>
      <CalendarDays aria-hidden />{label}<ChevronDown aria-hidden className="text-muted-foreground" />
    </PopoverTrigger>
    <PopoverContent align="start" className="w-80 max-w-[calc(100vw-2rem)] space-y-3">
      <div className="flex flex-wrap gap-1">
        {[7,30,90,365].filter((n) => !maxDays || n <= maxDays).map((n) =>
          <Button size="sm" type="button" variant={from === addDaysIso(today,1-n) && to === today ? "brandSubtle" : "ghost"} key={n}
            onClick={() => {setFrom(addDaysIso(today,1-n)); setTo(today);}}>{n}{t("d", " дн.")}</Button>)}
      </div>
      <div className="grid gap-2">
        <label className="space-y-1 text-label">{t("From", "Від")}
          <Input type="date" min={floor} max={today} value={from} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label className="space-y-1 text-label">{t("Through", "До")}
          <Input type="date" min={from} max={today} value={to} onChange={(e) => setTo(e.target.value)} />
        </label>
        {!valid && <p className="text-label text-destructive">{t("Select up to 366 available days.", "Виберіть до 366 доступних днів.")}</p>}
      </div>
      <div className="flex items-center justify-between gap-2">
        <span className="text-caption text-muted-foreground">{selection.tz}</span>
        <Button type="button" variant="brand" size="sm" disabled={!valid} onClick={() => {
          if (valid) {apply({...selection,from,to}); setOpen(false);}
        }}>{t("Apply", "Застосувати")}</Button>
      </div>
    </PopoverContent>
  </Popover>;
}

function Results({ data, t, locale, date, onProject, dates, refresh, person, setPerson, revision }: {
  data: TeamData; t: Translate; locale: string; date: (value: string) => string;
  onProject: (id: string) => void; dates: React.ReactNode; refresh: React.ReactNode;
  person: string; setPerson: (value: string) => void; revision: number;
}) {
  const [detail, setDetail] = useState<Detail | null>(null);
  const other = t("Other or unassigned", "Інші або без виконавця");
  const summary = useMemo(() => summarize(data, person, other), [data, person, other]);
  const { totals, people } = summary;
  const worker = people.find((p) => p.key === person);
  const canShow = !person || !!worker;
  const comparison = totals.previous === null ? t("Selected period", "За період")
    : ((totals.done > totals.previous ? "+" : "") + (totals.done - totals.previous) + t(" vs prior period", " до попер. періоду"));
  const names = labels(t);
  const tiles = [
    ["done", CircleCheck, "text-brand", comparison],
    ["open", CircleDot, "text-brand", totals.active + t(" started", " у роботі")],
    ["overdue", Clock3, totals.overdue ? "text-destructive" : "text-muted-foreground", t("Past due today", "Станом на сьогодні")],
    ["blocked", CircleAlert, totals.blocked ? "text-warning" : "text-muted-foreground", t("Awaiting resolution", "Потребують рішення")],
    ["activity", Activity, "text-brand", totals.days + t(" active days", " дн. активності")],
  ] as const;
  const inspect = (key: string, metric: Metric) => setDetail({worker:key, metric, range:""});
  const role = (kind: string) => kind === "agent" ? t("Agent", "Агент") : kind === "squad" ? t("Squad", "Група") : "";
  return <>
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0">
          <h2 className="truncate text-display-sm font-semibold tracking-tight">{worker?.name || t("Team overview", "Огляд команди")}</h2>
          <p className="mt-1 text-label text-muted-foreground">
            {[data.from + " – " + data.to, data.timezone].join(" · ")}
          </p>
        </div>
        <div className="flex items-center gap-2">
          {refresh}
          <Button type="button" size="sm" variant="brand" disabled={!canShow} onClick={() => setDetail({metric:"report",worker:person,range:""})}>
            <FileText aria-hidden />{t("Create report", "Створити звіт")}
          </Button>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {dates}
        <Filter set={onProject} options={[{value:"",label:t("All projects", "Усі проєкти")},...data.projects.map((p) => ({value:p.id,label:p.title}))]} value={data.project} />
        <Filter people set={setPerson} value={person} options={[{value:"",label:t("All assignees", "Усі виконавці")},...people.map((p) => ({
          value:p.key, label:[p.name,role(p.kind)].filter(Boolean).join(" · ") || "—",
        }))]} />
        {person && <Button type="button" size="sm" variant="ghost" onClick={() => setPerson("")}>{t("Back to team", "До команди")}</Button>}
      </div>
    </div>
    {canShow ? <>
      <div className="grid grid-cols-2 gap-y-4 border-y border-border py-5 @min-[705px]:grid-cols-5 @min-[705px]:divide-x">
        {tiles.map(([key, Icon, color, hint]) => (
          <button type="button" key={key} className="group min-w-0 px-3 text-left first:pl-0 focus-visible:outline-ring @min-[870px]:px-5"
            onClick={() => inspect(person,key)}>
            <span className="flex items-center gap-1.5 text-label font-medium text-muted-foreground group-hover:text-foreground">
              <Icon className={cn("size-4 shrink-0",color)} aria-hidden />{names[key]}
            </span>
            <span className="my-1 block text-display font-semibold tabular-nums tracking-tight group-hover:text-brand">{totals[key]}</span>
            <span className={cn("block text-caption text-muted-foreground", key === "done" && totals.previous !== null &&
              totals.done > totals.previous && "text-success")}>{hint}</span>
          </button>
        ))}
      </div>
      <AnalyticsCharts data={data} summary={summary} t={t} date={date} pick={(metric,range) => setDetail({worker:person,metric,range})} />
      {person && <section className="flex flex-wrap gap-x-6 gap-y-2 text-label text-muted-foreground">
        <span>{t("Last activity", "Остання активність")} · {totals.last || "—"}</span>
        <span>{t("Comments", "Коментарі")} · {totals.comments}</span>
        <span>{t("Median days to completion", "Медіана днів до завершення")} · {totals.lead ?? "—"}</span>
      </section>}
      <Comparison key={person} summary={summary} data={data} t={t} locale={locale} inspect={inspect} select={setPerson} />
      <p className="text-caption text-muted-foreground">{t(
        "Completions and activity use the selected period. Open work, deadlines and dependencies reflect today. Completions use the current assignee. Activity includes changes and comments by the author.",
        "Завершення й активність показані за вибраний період. Відкриті завдання, терміни й залежності показані на сьогодні. Завершення зараховано поточному виконавцю, зміни й коментарі — їх автору.")}</p>
      {detail && <Report key={detail.worker + detail.metric + detail.range + revision}
        data={data} detail={detail} t={t} onClose={() => setDetail(null)}
        summary={detail.worker === person ? summary : summarize(data, detail.worker, other)} />}
    </> : <p role="status">{t("This assignee is no longer available.", "Цей виконавець більше недоступний.")}</p>}
  </>;
}

export function TeamInsights({ wsId, timezone, uk, maxDays }: {
  wsId: string; timezone: string; uk: boolean; maxDays: number | null;
}) {
  const t: Translate = (en,ua) => uk ? ua : en;
  const locale = uk ? "uk-UA" : "en-US";
  const userId = useAuthStore((s) => s.user?.id);
  const today = todayIso(timezone);
  const initial = {from:addDaysIso(today, 1 - Math.min(30, maxDays ?? 30)), to:today, project:"", tz:timezone};
  const [selection,setSelection] = useState<Selection>(initial);
  const [person, setPerson] = useState("");
  const query = useQuery({
    queryKey: ["dashboard",wsId,"team",userId,maxDays,selection],
    queryFn: ({signal}) => fetchTeam(wsId,selection,signal),
    enabled: !!userId && !!wsId,
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: true,
  });
  const fmt = new Intl.DateTimeFormat(locale,{month:"short",day:"numeric",timeZone:"UTC"});
  const date = (value: string) => fmt.format(new Date(value));
  const dates = <Dates key={selection.from+selection.to} today={today} selection={selection} maxDays={maxDays} date={date} t={t} apply={setSelection} />;
  const refresh = <Button type="button" variant="outline" size="icon-sm" aria-label={t("Refresh team data", "Оновити дані команди")}
    disabled={query.isFetching} onClick={() => void query.refetch()}>
    <RefreshCw aria-hidden className={cn(query.isFetching && "animate-spin motion-reduce:animate-none")} />
  </Button>;
  return <div className="@container space-y-5 pb-8">
    {query.isError || !userId ? (
      <div className="space-y-3">
        <p role="alert">{t("Team data is unavailable. Check access or try a shorter period.", "Дані команди недоступні. Перевірте доступ або зменште період.")}</p>
        <div className="flex flex-wrap items-center gap-2">{dates}{refresh}
          <Button variant="outline" size="sm" onClick={() => setSelection(initial)}>{t("Reset filters", "Скинути фільтри")}</Button>
        </div>
      </div>
    ) : !query.data ? <div role="status" aria-label={t("Loading team data", "Завантаження даних команди")} className="space-y-4">
      <Skeleton className="h-9 w-48" /><Skeleton className="h-28 w-full" /><Skeleton className="h-64 w-full" />
    </div> : <Results data={query.data} t={t} locale={locale} date={date} dates={dates} refresh={refresh}
      person={person} setPerson={setPerson} revision={query.dataUpdatedAt}
      onProject={(project) => setSelection({...selection,project})} />}
  </div>;
}
