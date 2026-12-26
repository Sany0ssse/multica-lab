"use client";

import { useMemo, useState } from "react";
import { ArrowDown, ArrowUp, Bot, ChevronRight, Search, Users } from "@multica/ui/icons";
import { cn } from "@multica/ui/lib/utils";
import { Input } from "@multica/ui/components/ui/input";
import { Button } from "@multica/ui/components/ui/button";
import { compareRows, distance, type Metric, type Row, type Sort, type Summary, type TeamData } from "@multica/core/team-insights";
import type { Translate } from "./analytics-charts";

export function labels(t: Translate) {
  return {
    done: t("Completed", "Виконано"), open: t("Open", "Відкриті"),
    overdue: t("Overdue", "Прострочені"), blocked: t("Blocked", "Заблоковані"),
    age: t("Median age", "Вік, медіана"), activity: t("Activity", "Активність"),
    name: t("Assignee", "Виконавець"),
  };
}

function Avatar({ row }: { row: Row }) {
  const name = row.name.trim().split(/\s+/).slice(0, 2).map((token) => token[0]).join("").toUpperCase();
  return <span aria-hidden className={cn("grid size-7 shrink-0 place-items-center rounded-full text-caption font-medium",
    row.kind === "member" ? "bg-brand/10 text-brand" : "bg-muted text-muted-foreground")}>
    {row.kind === "member" ? name || "?" : row.kind === "agent" ? <Bot className="size-4" /> : <Users className="size-4" />}
  </span>;
}

function activityBins(data: TeamData, summary: Summary) {
  const days = summary.daily.length;
  const count = Math.min(days, 18);
  const bins = new Map<string, number[]>();
  let high = 1;
  for (const event of summary.events) {
    const row: number[] = bins.get(event.worker) ?? Array(count).fill(0);
    const i = Math.floor(distance(data.from, event.day) * count / days);
    row[i] = (row[i] ?? 0) + event.count;
    high = Math.max(row[i], high);
    bins.set(event.worker, row);
  }
  return { bins, high, empty: Array<number>(count).fill(0) };
}

export function Comparison({ summary, data, locale, t, inspect, select }: {
  summary: Summary; data: TeamData; locale: string; t: Translate;
  inspect: (key: string, metric: Metric) => void; select: (key: string) => void;
}) {
  const [sort, setSort] = useState<Sort>("done");
  const [desc, setDesc] = useState(true);
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const rows = compareRows(summary.rows, search, sort, desc, locale);
  const { bins, high, empty } = useMemo(() => activityBins(data, summary), [data, summary]);
  const columns = labels(t);
  const keys = ["name", "done", "open", "overdue", "blocked", "age", "activity"] as const;
  const pageSize = 25;
  const start = page * pageSize < rows.length ? page * pageSize : 0;
  const maxDone = Math.max(1, ...summary.rows.map((row) => row.done));
  return (
    <section>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 className="flex items-center gap-2 text-title-sm font-semibold">
          {t("Workload by assignee", "Навантаження за виконавцями")}
          <span className="text-label font-normal tabular-nums text-muted-foreground">{rows.length}</span>
        </h3>
        <div className="relative max-w-full">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden />
          <Input className="h-8 w-52 max-w-full pl-8 text-label" value={search} type="search"
            aria-label={t("Search assignees", "Пошук виконавців")} placeholder={t("Search assignees", "Пошук виконавців")}
            onChange={(e) => { setSearch(e.target.value); setPage(0); }} />
        </div>
      </div>
      <div className="overflow-x-auto rounded-xl border border-border">
        <table className="w-full text-right text-label tabular-nums">
          <thead className="border-b bg-muted/40 text-caption text-muted-foreground">
            <tr>{keys.map((key) => (
              <th key={key} aria-sort={sort === key ? desc ? "descending" : "ascending" : undefined}
                className={cn("whitespace-nowrap px-3 py-2 font-medium", key === "name" && "sticky left-0 z-10 bg-surface pl-4 text-left")}>
                <button type="button" className="inline-flex items-center gap-1 rounded-sm hover:text-foreground focus-visible:outline-ring"
                  onClick={() => {setSort(key); setDesc(sort === key ? !desc : key !== "name"); setPage(0);}}>
                  {columns[key]}{sort === key && (desc ? <ArrowDown className="size-3" /> : <ArrowUp className="size-3" />)}
                </button>
              </th>
            ))}</tr>
          </thead>
          <tbody className="divide-y divide-border">
            {rows.slice(start, start + pageSize).map((row) => (
              <tr key={row.key} className="group hover:bg-muted/30">
                <th scope="row" className="sticky left-0 z-10 bg-surface py-2 pr-2 pl-4 text-left font-medium">
                  <button type="button" className="flex min-h-8 max-w-36 items-center gap-2 rounded-md text-left hover:text-brand focus-visible:outline-ring @xl:max-w-52"
                    aria-label={t("View individual report", "Звіт виконавця") + " · " + row.name} onClick={() => select(row.key)}>
                    <Avatar row={row} />
                    <span className="truncate">{row.name || "—"}</span><ChevronRight aria-hidden className="size-3 shrink-0 text-muted-foreground" />
                  </button>
                </th>
                {keys.map((key) => key === "name" ? null : (
                  <td key={key} className="px-3 py-1">
                    <button type="button" aria-label={[row.name,columns[key],row[key] ?? "—"].join(" · ")}
                      onClick={() => inspect(row.key, key)}
                      className={cn("ml-auto inline-flex min-h-8 min-w-8 items-center justify-end gap-2 rounded-sm whitespace-nowrap hover:text-brand focus-visible:outline-ring",
                        row[key] === 0 && "text-muted-foreground",
                        key === "overdue" && row.overdue > 0 && "font-medium text-destructive",
                        key === "blocked" && row.blocked > 0 && "font-medium text-warning")}>
                      {key === "done" && <span className="hidden h-1.5 w-14 overflow-hidden rounded-full bg-muted @min-[890px]:block">
                        <span className="block h-full rounded-full bg-brand" style={{width: row.done / maxDone * 100 + "%"}} />
                      </span>}
                      {key === "activity" && <span aria-hidden className="flex h-4 gap-0.5">
                        {(bins.get(row.key) ?? empty).map((count, i) => <span key={i} className={cn("w-1.5 rounded-xs", count ? "bg-brand" : "bg-muted")}
                          style={{opacity: count ? 0.3 + 0.7 * Math.sqrt(count / high) : 1}} />)}
                      </span>}
                      <span className="min-w-5">{key === "age" && row.age !== null ? row.age + t(" d", " дн.") : row[key] ?? "—"}</span>
                    </button>
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        {!rows.length && <p className="p-5 text-center text-label text-muted-foreground">{t("No matching assignees.", "Виконавців не знайдено.")}</p>}
      </div>
      {rows.length > pageSize && <div className="mt-2 flex items-center justify-end gap-2">
        <Button size="sm" variant="outline" disabled={!start} onClick={() => setPage(page - 1)}>{t("Back", "Назад")}</Button>
        <span className="text-label">{start+1}–{Math.min(rows.length, start+pageSize)} / {rows.length}</span>
        <Button size="sm" variant="outline" disabled={start+pageSize >= rows.length} onClick={() => setPage(page + 1)}>{t("Next", "Далі")}</Button>
      </div>}
      <p className="mt-3 text-caption text-muted-foreground">{t(
        "Select a name for an individual report or a value to inspect the issues. Darker cells indicate more recorded activity over the period.",
        "Виберіть ім’я для особистого звіту або число для перегляду завдань. Темніші клітинки означають більше записів про активність за період.")}</p>
    </section>
  );
}
