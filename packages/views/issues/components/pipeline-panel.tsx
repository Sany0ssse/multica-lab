"use client";

import { useState } from "react";
import type { Studio, StudioAction } from "@multica/core/issue-pipeline";
import { Check, ChevronRight, Play, RotateCcw, Square, Workflow } from "@multica/ui/icons";
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription,
  AlertDialogFooter, AlertDialogHeader, AlertDialogTitle, AlertDialogTrigger,
} from "@multica/ui/components/ui/alert-dialog";
import { Button } from "@multica/ui/components/ui/button";
import { cn } from "@multica/ui/lib/utils";
import { Assignment, useStudioAgents } from "./studio-agents";

interface Props {
  data: Studio;
  wsId: string;
  closed: boolean;
  uk: boolean;
  busy: boolean;
  send: (action: StudioAction) => Promise<boolean>;
}

export function PipelinePanel({ data, wsId, uk, closed, busy, send }: Props) {
  const t = (en: string, ua: string) => uk ? ua : en;
  const pipeline = data.pipeline;
  const active = pipeline && pipeline.stage !== "done" && pipeline.stage !== "cancelled";
  const { options, loading, error, userId } = useStudioAgents(wsId, uk, "pipeline");
  const [selected, setSelected] = useState(["", "", ""]);
  const [confirm, setConfirm] = useState(false);
  const [stop, setStop] = useState(false);
  const roles = [t("Executor", "Виконавець"), t("Reviewer", "Рецензент"), t("Fixer", "Агент виправлень")];
  const ready = !busy && !loading && !error && !closed && new Set(selected).size === 3 &&
    selected.every((id) => options.some((agent) => agent.id === id));
  const names = (id: string) => options.find((agent) => agent.id === id)?.label ?? t("Unavailable", "Недоступно");
  const stages = {
    execute: t("Execution", "Виконання"),
    review: t("Review", "Перевірка"),
    rework: t("Repair", "Виправлення"),
    ci: t("Waiting for CI", "Очікування CI"),
    needs_human: t("Human review needed", "Потрібна перевірка людиною"),
    done: t("Completed", "Завершено"),
    cancelled: t("Cancelled", "Скасовано"),
  };
  const path = ["execute", "review", "rework", "ci"] as const;
  const details = t(
    "Automatic completion requires successful checks on the latest linked pull request and evidence for each acceptance criterion. Without a pull request, a person decides.",
    "Для автоматичного завершення потрібні успішні перевірки останнього коміту пов’язаного PR і докази за кожним критерієм. Без PR рішення ухвалює людина.",
  );
  return (
    <div className="space-y-3">
      <h3 className="flex items-center gap-2 font-semibold">
        <Workflow aria-hidden className="size-4 text-brand" />
        {t("Run with independent review", "Виконання з незалежною перевіркою")}
      </h3>
      <p className="text-label text-muted-foreground">
        {t("This optional run is separate from project handoffs. The issue stays assigned to its current owner during review.",
          "Цей запуск відокремлений від передач між етапами проєкту. Під час перевірки виконавець завдання залишається тим самим.")}
      </p>
      <ol className="flex flex-wrap items-center gap-x-2 gap-y-1 text-label text-muted-foreground">
        {path.map((step, index) => (
          <li key={step} aria-current={pipeline?.stage === step ? "step" : undefined}
            className={cn("flex items-center gap-2", pipeline?.stage === step && "font-semibold text-brand")}>
            {index > 0 && <ChevronRight className="size-3 text-muted-foreground" aria-hidden />}
            {step === "ci" ? t("GitHub CI", "GitHub CI") : step === "rework" ? t("Repair if needed", "За потреби виправлення") : stages[step]}
          </li>
        ))}
      </ol>
      {pipeline && <div className="space-y-2 border-y border-border py-3 text-label">
        <div className="flex flex-wrap items-center justify-between gap-1">
          <strong role="status" className="inline-flex items-center gap-1 font-semibold">
            {pipeline.stage === "done" && <Check className="size-4" aria-hidden />}
            {stages[pipeline.stage]}
          </strong>
          <span className="text-muted-foreground">{t("Attempt", "Спроба") + " " + pipeline.attempt}</span>
        </div>
        <dl className="grid gap-2 @md:grid-cols-3">
          {[pipeline.executor_id, pipeline.reviewer_id, pipeline.fixer_id].map((id, i) => <div key={i}>
            <dt className="text-caption text-muted-foreground">{roles[i]}</dt>
            <dd>{loading ? "…" : names(id)}</dd>
          </div>)}
        </dl>
        {pipeline.reason && <p className="whitespace-pre-wrap">{pipeline.reason}</p>}
        {pipeline.evidence && <details>
          <summary className="cursor-pointer font-medium">{t("Evidence", "Докази")}</summary>
          <p className="max-h-60 overflow-auto whitespace-pre-wrap">{pipeline.evidence}</p>
        </details>}
        {active && <div className="flex flex-wrap gap-2">
          {pipeline.stage === "needs_human" && !closed && pipeline.operator_id === userId && (
            <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void send({ action: "pipeline_retry" })}>
              <RotateCcw aria-hidden />{t("Retry pipeline", "Повторити конвеєр")}
            </Button>
          )}
          <AlertDialog open={stop} onOpenChange={setStop}>
            <AlertDialogTrigger render={<Button type="button" size="sm" variant="ghost" disabled={busy} />}>
              <Square aria-hidden />{t("Stop pipeline", "Зупинити конвеєр")}
            </AlertDialogTrigger>
            <AlertDialogContent>
              <AlertDialogHeader>
                <AlertDialogTitle>{t("Stop future steps?", "Зупинити наступні кроки?")}</AlertDialogTitle>
                <AlertDialogDescription>{t("The current run may still finish.", "Уже запущений агент може завершити роботу.")}</AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel>{t("Keep running", "Не зупиняти")}</AlertDialogCancel>
                <AlertDialogAction variant="destructive" disabled={busy} onClick={() => {
                  setStop(false);
                  void send({ action: "pipeline_cancel" });
                }}>
                  {t("Stop future steps", "Зупинити наступні кроки")}
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        </div>}
      </div>}
      <p className="text-label text-muted-foreground">{details}</p>
      {!active && (closed ? <p>{t("Reopen the issue to start a run.", "Щоб почати, знову відкрийте завдання.")}</p>
        : error ? <p role="alert">{t("Could not load agents.", "Не вдалося завантажити агентів.")}</p>
        : loading ? <p role="status">{t("Loading agents…", "Завантаження агентів…")}</p>
        : options.length < 3 ? <p className="text-label">{t("Three different agents with a runtime are required.", "Потрібні три різні агенти з підключеними середовищами.")}</p>
        : <>
          <div className="grid gap-3 @lg:grid-cols-3">
            {roles.map((name, i) => <Assignment key={i} name={name}
              choices={options.filter((agent) => !selected.some((id, n) => n !== i && id === agent.id))}
              value={selected[i] ?? ""} empty={t("Choose an agent", "Виберіть агента")} disabled={busy}
              onChange={(id) => setSelected(selected.map((old, n) => n === i ? id : old))} />)}
          </div>
          <div className="flex justify-end">
            <AlertDialog open={confirm} onOpenChange={setConfirm}>
              <AlertDialogTrigger render={<Button type="button" variant="brand" disabled={!ready} />}>
                <Play aria-hidden />{t("Start pipeline", "Запустити конвеєр")}
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>{t("Queue work on this issue?", "Запустити роботу над завданням?")}</AlertDialogTitle>
                  <AlertDialogDescription>
                    {t("These agents can use their configured tools and edit files. Normal usage charges apply.",
                      "Агенти можуть використовувати налаштовані інструменти та змінювати файли. Виклики можуть бути платними.")}
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <dl className="space-y-1 text-label">
                  {selected.map((id, i) => <div key={i} className="flex justify-between gap-2">
                    <dt>{roles[i]}</dt><dd className="min-w-0 truncate font-medium">{names(id)}</dd>
                  </div>)}
                </dl>
                <AlertDialogFooter>
                  <AlertDialogCancel>{t("Cancel", "Скасувати")}</AlertDialogCancel>
                  <AlertDialogAction variant="brand" disabled={!ready} onClick={() => {
                    if (!ready) return;
                    setConfirm(false);
                    void send({ action: "pipeline_start", executor_id: selected[0]!, reviewer_id: selected[1]!, fixer_id: selected[2]! });
                  }}>{t("Confirm and run", "Підтвердити запуск")}</AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </div>
        </>)}
    </div>
  );
}
