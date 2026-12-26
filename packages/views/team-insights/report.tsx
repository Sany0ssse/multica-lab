"use client";

import { useState } from "react";
import {
  age, blocked, csv, done, open, overdue, type Issue, type Metric, type Summary, type TeamData,
} from "@multica/core/team-insights";
import { issueRouteRef, useWorkspacePaths } from "@multica/core/paths";
import { Button } from "@multica/ui/components/ui/button";
import { Checkbox } from "@multica/ui/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@multica/ui/components/ui/dialog";
import { Input } from "@multica/ui/components/ui/input";
import { ArrowUpRight, Download, FileText } from "@multica/ui/icons";
import { AppLink, useNavigation } from "../navigation";
import { bandFor, type Translate } from "./analytics-charts";
import { labels } from "./comparison";

export type Detail = { metric: Metric | "report"; range: string; worker: string };
type Props = {
  data: TeamData;
  summary: Summary;
  detail: Detail;
  onClose: () => void;
  t: Translate;
};

function download(name: string, value: string, mime: string) {
  const url = URL.createObjectURL(new Blob([value], {type: mime + ";charset=utf-8"}));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  const release = URL.revokeObjectURL.bind(URL);
  setTimeout(() => release(url), 1000);
}

export function evidenceFor(data: TeamData, summary: Summary, {metric, range}: Detail) {
  const [from, to] = range.split("/");
  const matches = (day: string) => !from || !to || (day >= from && day <= to);
  const hits = new Map<string, number>();
  for (const e of summary.events) {
    if (matches(e.day)) hits.set(e.issue, (hits.get(e.issue) ?? 0) + e.count);
  }
  let issues: Issue[];
  switch (metric) {
    case "age": issues = summary.issues.filter((i) => open(i) && (!range || bandFor(age(i, data.today)) === range)); break;
    case "activity": issues = summary.activityIssues.filter((i) => hits.has(i.id)); break;
    case "done": issues = summary.issues.filter((i) => done(i, data) && matches(i.completed!)); break;
    case "overdue": issues = summary.issues.filter((i) => overdue(i, data.today)); break;
    case "blocked": issues = summary.issues.filter(blocked); break;
    case "open": issues = summary.issues.filter(open); break;
    case "report": issues = summary.issues.filter((i) => open(i) || done(i, data)); break;
  }
  issues.sort((a, b) => metric === "age" ? a.created.localeCompare(b.created)
    : metric === "activity" ? (hits.get(b.id) ?? 0) - (hits.get(a.id) ?? 0)
    : Number(open(b)) - Number(open(a)) || Number(blocked(b)) - Number(blocked(a)) ||
      (a.due ?? "z").localeCompare(b.due ?? "z") || (b.completed ?? "").localeCompare(a.completed ?? ""));
  return { issues, hits };
}

export function planning(data: TeamData, summary: Summary, t: Translate) {
  const current = summary.issues.filter(open);
  const first = current.filter(blocked).sort((a,b) => b.blockers.length - a.blockers.length)[0];
  const late = current.filter((i) => overdue(i, data.today)).sort((a,b) => a.due!.localeCompare(b.due!))[0];
  const oldest = current.sort((a,b) => a.created.localeCompare(b.created))[0];
  const recommendations: Array<{ issue: Issue; text: string }> = [];
  if (first) recommendations.push({
    issue: first, text: first.blockers.length
      ? t("Resolve dependencies", "Усуньте залежності") + " · " + first.blockers.join(", ")
      : t("Identify the missing dependency or decision", "Уточніть, якої залежності чи рішення бракує"),
  });
  if (late) recommendations.push({ issue: late,
    text: t("Revisit the earliest missed deadline", "Перегляньте найдавніший пропущений термін") + " · " + late.due });
  if (oldest && age(oldest, data.today) > 14 && oldest !== first && oldest !== late) recommendations.push({
    issue: oldest, text: t("Review scope of the oldest open issue", "Перегляньте обсяг найдавнішого відкритого завдання"),
  });
  return recommendations;
}

export function Report({ data, summary, detail, onClose, t }: Props) {
  const [search, setSearch] = useState("");
  const [limit, setLimit] = useState(50);
  const [reviewed, setReviewed] = useState(false);
  const paths = useWorkspacePaths();
  const navigation = useNavigation();
  const href = (issue: Issue) => paths.issueDetail(issueRouteRef(issue));
  const columns = labels(t);
  const { totals, rows, daily } = summary;
  const { metric, worker, range } = detail;
  const report = metric === "report";
  const { issues, hits } = evidenceFor(data, summary, detail);
  const filtered = issues.filter((i) => (i.identifier + " " + i.title).toLowerCase().includes(search.trim().toLowerCase()));
  const title = report ? worker ? t("Individual report", "Особистий звіт") : t("Team report", "Командний звіт") : columns[metric];
  const project = data.projects.find((p) => p.id === data.project)?.title ?? t("All projects", "Усі проєкти");
  const subject = summary.people.find((p) => p.key === worker)?.name;
  const dates = metric === "age" || metric === "overdue" || metric === "blocked" || metric === "open"
    ? [data.today, range && range + t(" days", " дн.")].filter(Boolean).join(" · ")
    : range ? range.replace("/", " – ") : data.from + " – " + data.to;
  const scope = [subject, project, dates, data.timezone].filter(Boolean).join(" · ");
  const recommendations = planning(data, summary, t);
  const base = ["team",data.from,data.to,worker ? "individual" : "summary"].join("-");
  const asOf = t("Open work as of", "Відкриті завдання на") + " " + data.today;
  const descriptor = t(
    "Completion uses the latest recorded change into the current done status and the current assignee. Activity counts authored issue changes and comments. Only visible dependencies are included.",
    "Завершення рахуємо за останнім переходом у поточний завершений статус і поточним виконавцем. Активність охоплює зміни й коментарі автора. Враховано лише видимі залежності.");
  const text = (value: string) => value.replace(/[\n\r\t]/g, " ").replace(/[\\`*_[\]<>|#!]/g, "\\$&");
  const entries = [
    columns.done + " · " + totals.done + (totals.previous === null ? "" : " (" + t("previous", "попередній період") + " " + totals.previous + ")"),
    t("Median days to completion", "Медіана днів до завершення") + " · " + (totals.lead ?? "—"),
    [columns.open + " " + totals.open, columns.overdue + " " + totals.overdue, columns.blocked + " " + totals.blocked,
      columns.age + " " + (totals.age ?? "—")].join(" · "),
    [columns.activity + " " + totals.activity, t("Comments", "Коментарі") + " " + totals.comments, t("Active days", "Активні дні") + " " + totals.days].join(" · "),
  ];
  const reviewedLabel = t("Reviewed locally", "Переглянуто локально");
  const plan = t("Planning priorities", "Пріоритети планування");
  const evidence = t("Issue evidence", "Підтвердження в завданнях");
  const connection = (i: Issue) => navigation.getShareableUrl(href(i));
  const exportText = () => {
    const lines = [
      "# " + title, "", text(scope), asOf, reviewed ? reviewedLabel : t("Draft", "Чернетка"), "",
      ...entries.map((line) => "- " + line), "", descriptor, "",
      "## " + t("Workload", "Навантаження"), "",
      ...rows.map((r) => "- " + text(r.name) + " · " + [columns.done + " " + r.done, columns.open + " " + r.open,
        columns.overdue + " " + r.overdue, columns.blocked + " " + r.blocked, columns.age + " " + (r.age ?? "—"),
        columns.activity + " " + r.activity].join(" · ")), "",
      ...(recommendations.length ? ["## " + plan, "", ...recommendations.map((r) => "- " + text(r.issue.identifier + " · " + r.text)), ""] : []),
      "## " + evidence, "",
      ...issues.map((i) => "- [" + text(i.identifier) + "](" + connection(i) + ") " + text(i.title) + " · " +
        text([i.status, i.completed ?? i.due, i.blockers.join(", ")].filter(Boolean).join(" · "))), "",
      "## " + t("Daily history", "Поденна історія"), "",
      ...daily.map((d) => "- " + d.day + " · " + columns.done + " " + d.done + " · " + columns.activity + " " + d.activity),
    ];
    download(base+".md", lines.join("\n"), "text/markdown");
  };
  const exportSheet = () => download(base+".csv", csv([
    [t("From", "З"),t("Through", "До"),t("Project", "Проєкт"),columns.name,columns.done,t("Previous", "Попередній період"),
      t("Snapshot", "Стан на"),columns.open,columns.overdue,columns.blocked,columns.age,columns.activity,
      t("Comments", "Коментарі"),t("Active days", "Днів активності"),t("Last activity", "Остання активність")],
    ...rows.map((r) => [data.from,data.to,project,r.name,r.done,r.previous,data.today,r.open,r.overdue,r.blocked,
      r.age,r.activity,r.comments,r.days,r.last]),
  ]), "text/csv");
  return <Dialog open onOpenChange={(value) => {if (!value) onClose();}}>
    <DialogContent className="min-w-0 gap-4 p-5 sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription className="break-words">{scope}</DialogDescription>
      </DialogHeader>
      {report && <>
        <div className="space-y-1 rounded-lg bg-muted/50 p-3 text-label tabular-nums">
          <strong>{asOf}</strong>{entries.map((entry) => <p key={entry}>{entry}</p>)}
        </div>
        {recommendations.length > 0 && <div className="space-y-1 text-label"><h4 className="font-semibold">{plan}</h4>
          {recommendations.map(({issue, text}, index) => <p key={index}><AppLink href={href(issue)} className="font-medium text-brand hover:underline">{issue.identifier}</AppLink> · {text}</p>)}
        </div>}
        <p className="text-caption text-muted-foreground">{descriptor}</p>
        <div className="flex flex-wrap items-center gap-2">
          <label className="mr-auto flex items-center gap-2 text-label"><Checkbox checked={reviewed}
            onCheckedChange={setReviewed} />{reviewedLabel}</label>
          <Button size="sm" variant="outline" type="button" onClick={exportSheet}><Download />CSV</Button>
          <Button size="sm" variant="brand" type="button" onClick={exportText}><FileText />{t("Export report", "Експорт звіту")}</Button>
        </div>
      </>}
      <div className="space-y-2">
        <h4 className="text-label font-semibold">{evidence} · {issues.length}</h4>
        <Input type="search" aria-label={t("Search issues", "Пошук завдань")} placeholder={t("Search issues", "Пошук завдань")}
          value={search} onChange={(e) => { setSearch(e.target.value); setLimit(50); }} />
        <ul className="max-h-72 divide-y overflow-auto">
          {filtered.slice(0,limit).map((i) => <li key={i.id} className="py-2 text-label">
            <AppLink href={href(i)} className="inline-flex max-w-full items-center gap-2 rounded-sm font-medium hover:text-brand">
              <span className="shrink-0 text-muted-foreground">{i.identifier}</span><span className="truncate">{i.title}</span><ArrowUpRight aria-hidden className="size-3 shrink-0" />
            </AppLink>
            <p className="text-caption text-muted-foreground">{[i.status, i.completed, i.due && t("Due ", "Термін ") + i.due,
              open(i) && age(i,data.today) + t(" days open"," дн. відкрито"), hits.get(i.id) && columns.activity + " " + hits.get(i.id)].filter(Boolean).join(" · ")}</p>
            {i.blockers.length > 0 && <p className="text-caption">{t("Waiting for", "Очікує на")}{" "}
              {i.blockers.map((ref) => <AppLink key={ref} className="mr-1 text-brand hover:underline"
                href={paths.issueDetail(issueRouteRef({id:ref,identifier:ref}))}>{ref}</AppLink>)}</p>}
          </li>)}
        </ul>
        {limit < filtered.length && <Button size="sm" variant="outline" onClick={() => setLimit(limit + 50)}>{t("Show more", "Показати ще")}</Button>}
        {!filtered.length && <p className="text-label text-muted-foreground">{t("No matching issues.", "Завдань не знайдено.")}</p>}
      </div>
    </DialogContent>
  </Dialog>;
}
