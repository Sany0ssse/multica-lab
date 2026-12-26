"use client";

import { useId, useRef, useState } from "react";
import {
  ArrowRight, BookOpen, Check, ChevronDown, ChevronRight, Circle, CircleCheck,
  XCircle, ListChecks, Compass, GitPullRequest, Layers3, LoaderCircle,
  Plus, RefreshCw, Trash2, Workflow,
} from "@multica/ui/icons";
import { useStudio, type Studio, type StudioAction } from "@multica/core/issue-pipeline";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@multica/ui/components/ui/collapsible";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
import { Textarea } from "@multica/ui/components/ui/textarea";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@multica/ui/components/ui/tabs";
import { cn } from "@multica/ui/lib/utils";
import { InterfaceResults } from "./interface-results";
import { PipelinePanel } from "./pipeline-panel";
import { ResearchTab } from "./research-flow";

type Props = {
  wsId: string; issueId: string; title: string; locale: string; closed: boolean; projectId: string | null;
  onDelegate: (prompt: string) => void;
};
type Text = (en: string, ua: string) => string;
type Editor = { t: Text; busy: boolean; send: (action: StudioAction) => Promise<boolean> };
type Item = Studio["criteria"][number];

function Remove({ onRemove, t, busy }: Pick<Editor, "t" | "busy"> & { onRemove: () => void }) {
  const [confirm, setConfirm] = useState(false);
  return confirm ? <span className="inline-flex gap-1">
    <Button size="sm" type="button" variant="outline" disabled={busy} onClick={() => setConfirm(false)}>{t("Cancel", "Скасувати")}</Button>
    <Button size="sm" type="button" variant="destructive" disabled={busy} onClick={() => { setConfirm(false); onRemove(); }}>{t("Remove", "Видалити")}</Button>
  </span> : <Button size="sm" type="button" variant="ghost" aria-label={t("Remove", "Видалити")} disabled={busy} onClick={() => setConfirm(true)}>
    <Trash2 aria-hidden />
  </Button>;
}

function Criterion({ item, scope, t, send, busy }: Editor & { item: Item; scope: string }) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState("");
  const id = useId();
  const stale = Boolean(item.scope && item.scope !== scope);
  const needsReview = stale || item.result === "open";
  const Icon = needsReview ? Circle : item.result === "pass" ? CircleCheck : XCircle;
  const verdict = stale ? t("Review again", "Перевірити знову") : item.result === "pass"
    ? t("Passed", "Пройдено") : item.result === "fail" ? t("Failed", "Не пройдено") : t("Review", "Перевірити");
  const save = async (result: "pass" | "fail") => {
    if (await send({ action: "evaluate", id: item.id, result, evidence: value.trim() })) {
      setEditing(false);
      setValue("");
    }
  };
  return <li className="py-2">
    <button type="button" className="flex w-full items-start gap-2 rounded-md py-1 text-left hover:text-brand focus-visible:outline-ring" aria-expanded={editing} onClick={() => setEditing(!editing)}>
      <Icon aria-hidden className={cn("mt-0.5 size-4 shrink-0", needsReview ? "text-muted-foreground" : item.result === "pass" ? "text-success" : "text-destructive")} />
      <span className="min-w-0 flex-1">{item.text}</span>
      <span className="max-w-[35%] text-right text-caption text-muted-foreground">{verdict}</span>
      <ChevronDown aria-hidden className={cn("mt-0.5 size-4 shrink-0 text-muted-foreground motion-safe:transition-transform", editing && "rotate-180")} />
    </button>
    {editing && <div className="mt-2 space-y-2 pb-1 sm:pl-6">
      {item.evidence && <div className="border-l-2 border-border pl-3 text-label text-muted-foreground">
        <p>{stale ? t("The task or its code changed. Record a fresh check.", "Завдання або код змінилися. Перевірте ще раз.") : t("Previous evidence", "Попередній доказ")}</p>
        <p className="whitespace-pre-wrap text-foreground">{item.evidence}</p>
        <time dateTime={item.at}>{item.at.slice(0, 16).replace("T", " ")} UTC</time>
      </div>}
      <label className="block text-label font-medium" htmlFor={id}>{t("Evidence", "Доказ")}</label>
      <Textarea disabled={busy} id={id} rows={2} maxLength={2000} placeholder={t("What did you run? What happened?", "Що ви перевірили? Який результат?")} value={value} onChange={(e) => setValue(e.target.value)} />
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex gap-2">
          <Button size="sm" type="button" variant="brand" disabled={busy || !value.trim()} onClick={() => void save("pass")}><Check />{t("Pass", "Пройдено")}</Button>
          <Button size="sm" type="button" variant="outline" disabled={busy || !value.trim()} onClick={() => void save("fail")}><XCircle />{t("Fail", "Не пройдено")}</Button>
        </div>
        <Remove t={t} busy={busy} onRemove={() => void send({ action: "remove", id: item.id })} />
      </div>
    </div>}
  </li>;
}

function Checks({ data, t }: { data: Studio; t: Text }) {
  const labels: Record<string, string> = {
    unlinked: t("No pull requests linked", "Немає пов’язаних запитів"),
    pending: t("Running", "Виконується"), passed: t("Passed", "Пройдено"),
    failed: t("Failed", "Не пройдено"), stale: t("Awaiting current results", "Очікуємо актуальних результатів"),
    skipped: t("Skipped", "Пропущено"), neutral: t("Neutral", "Нейтрально"),
  };
  const ci = data.ci;
  return <div className="mt-4 border-t pt-3">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h4 className="flex items-center gap-2 text-label font-medium"><GitPullRequest className="size-4" />{t("GitHub CI", "GitHub CI")}</h4>
      <span className={cn("text-caption text-muted-foreground", ci.status === "failed" && "text-destructive", ci.status === "passed" && "text-success")}>{labels[ci.status]}</span>
    </div>
    {ci.pulls.map((pr) => <details className="mt-2 text-label" key={pr.repo + "/" + pr.number}>
      <summary className="cursor-pointer">{pr.repo} #{pr.number} · <code>{pr.head.slice(0, 8)}</code> · {labels[pr.status] ?? pr.status}</summary>
      <ul className="mt-2 space-y-1 pl-3">{pr.checks.map((check, idx) =>
        <li key={idx} className="flex justify-between gap-2"><span>{check.name}</span><span>{labels[check.status] ?? check.status}</span></li>)}</ul>
    </details>)}
    {ci.pulls.length > 0 && <p className="mt-2 text-caption text-muted-foreground">{t("Checks cover linked commits. The pipeline reviews the submitted files separately.", "CI стосується пов’язаних комітів. Конвеєр перевіряє надані файли окремо.")}</p>}
  </div>;
}

function Acceptance({ data, ...editor }: Editor & { data: Studio }) {
  const { t, busy, send } = editor;
  const [text, setText] = useState("");
  const label = t("Acceptance criterion", "Критерій приймання");
  const count = data.criteria.filter((c) => c.result === "pass" && c.scope === data.scope).length;
  return <>
    <div className="flex items-center justify-between gap-3">
      <h3 className="font-semibold">{t("Acceptance criteria", "Критерії приймання")}</h3>
      {data.criteria.length > 0 && <span className="text-label tabular-nums text-muted-foreground">{count} / {data.criteria.length}</span>}
    </div>
    <p className="mt-1 text-label text-muted-foreground">{t("Add a requirement to block completion until someone records a passing check.", "Додайте вимогу, щоб завдання можна було завершити лише після успішної перевірки з доказом.")}</p>
    {data.criteria.length > 0 && <ol className="mt-2 divide-y">{data.criteria.map((item) =>
      <Criterion key={item.id + data.scope + item.at} item={item} scope={data.scope} {...editor} />)}</ol>}
    <form className="mt-3 flex flex-wrap gap-2" onSubmit={async (e) => {
      e.preventDefault();
      if (text.trim() && await send({ action: "add", text: text.trim() })) setText("");
    }}>
      <Input disabled={busy} className="min-w-32 flex-1" aria-label={label} maxLength={500} placeholder={t("What must work?", "Що має працювати?")} value={text} onChange={(e) => setText(e.target.value)} />
      <Button variant="brand" type="submit" disabled={busy || !text.trim()}><Plus />{t("Add", "Додати")}</Button>
    </form>
    <InterfaceResults data={data} {...editor} />
    <Checks data={data} t={t} />
  </>;
}

function Lessons({ data, t, send, busy, projectId }: Editor & { data: Studio; projectId: string | null }) {
  const [rule, setRule] = useState("");
  const [evidence, setEvidence] = useState("");
  const title = t("Reusable lesson", "Урок для команди");
  const why = t("Supporting evidence", "Підстава для уроку");
  if (!projectId) return <p className="text-label text-muted-foreground">
    {t("Add this issue to a project before proposing or reusing lessons.", "Додайте завдання до проєкту, щоб пропонувати або використовувати уроки.")}
  </p>;
  const library = data.library.filter((item) => item.project_id === projectId);
  return <div className="space-y-3">
    <h3 className="font-semibold">{t("Lessons for this project", "Уроки для цього проєкту")}</h3>
    <p className="text-label text-muted-foreground">{t("A manager can approve the lesson for other issues in this project. Leave out credentials and personal information.", "Після схвалення керівником урок стане доступним в інших завданнях проєкту. Не додавайте паролі чи особисті дані.")}</p>
    <form className="space-y-2" onSubmit={async (e) => {
      e.preventDefault();
      if (rule.trim() && evidence.trim() && await send({ action: "propose", text: rule.trim(), evidence: evidence.trim() })) { setRule(""); setEvidence(""); }
    }}>
      <Input disabled={busy} aria-label={title} placeholder={t("What should we check next time?", "Що перевірити наступного разу?")} maxLength={500} value={rule} onChange={(e) => setRule(e.target.value)} />
      <Textarea disabled={busy} aria-label={why} placeholder={t("What problem did this catch?", "Яку проблему це допомогло виявити?")} maxLength={2000} value={evidence} onChange={(e) => setEvidence(e.target.value)} />
      <Button size="sm" type="submit" variant="brand" disabled={busy || !rule.trim() || !evidence.trim()}><Plus />{t("Propose lesson", "Запропонувати урок")}</Button>
    </form>
    <ul className="divide-y">{data.lessons.filter((item) => item.project_id === projectId).map((l) => <li className="space-y-1 py-3" key={l.id}>
      <p className="font-medium">{l.text}</p><p className="whitespace-pre-wrap text-label text-muted-foreground">{l.evidence}</p>
      <div className="flex flex-wrap items-center justify-between gap-1">
        {l.approved ? <span className="inline-flex items-center gap-1 text-label text-brand"><CircleCheck className="size-4" />{t("Approved", "Схвалено")}</span> :
          data.can_manage_lessons ? <Button size="sm" variant="outline" disabled={busy} onClick={() => void send({ action: "approve", id: l.id })}>{t("Approve", "Схвалити")}</Button> : <span>{t("Awaiting approval", "Очікує схвалення")}</span>}
        {data.can_manage_lessons && <Remove t={t} busy={busy} onRemove={() => void send({ action: "forget", id: l.id })} />}
      </div>
    </li>)}</ul>
    {library.length > 0 && <><h4 className="text-label font-semibold">{t("From other issues", "З інших завдань")}</h4>
      {library.map((l) => {
        const used = data.criteria.some((c) => c.text.toLowerCase() === l.text.toLowerCase());
        return <div key={l.id} className="space-y-1 border-t pt-3">
          <p className="text-caption text-muted-foreground">#{l.number} · {l.title}</p>
          <p>{l.text}</p><p className="text-label text-muted-foreground">{l.evidence}</p>
          <Button size="sm" variant="ghost" disabled={busy || used} onClick={() => void send({ action: "add", text: l.text })}>
            {used ? <Check /> : <ArrowRight />}{used ? t("Added", "Додано") : t("Use as criterion", "Додати до критеріїв")}
          </Button>
        </div>;
      })}</>}
  </div>;
}

export function IssueStudio({ wsId, issueId, title, locale, closed, projectId, onDelegate }: Props) {
  const uk = locale?.startsWith("uk") ?? false;
  const t: Text = (en, ua) => uk ? ua : en;
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState("acceptance");
  const lock = useRef(false);
  const { query, save } = useStudio(wsId, issueId, uk ? "uk" : "en", projectId, open);
  const data = query.data;
  const send = async (action: StudioAction) => {
    if (!data || !open || lock.current || query.isError) return false;
    lock.current = true;
    try {
      await save.mutateAsync({ ...action, scope: data.scope, version: data.version });
      return true;
    } catch { return false; }
    finally { lock.current = false; }
  };
  const busy = save.isPending || query.isError;
  const editor = { t, send, busy };
  const pending = data?.criteria.filter((c) => c.result !== "pass" || c.scope !== data.scope).length ?? 0;
  const attention = (data?.interface && (data.interface.status === "failed" || (data.interface.status === "passed" && !data.ready))) || data?.pipeline?.stage === "needs_human" || data?.ci.status === "failed" ||
    data?.research?.flow?.status === "failed" || data?.research?.status === "unresolved";
  const needsDecision = data?.research?.status === "decide" && data.research.flow?.status === "waiting_decision";
  const tabs = [
    ["acceptance", ListChecks, t("Checks", "Перевірки")],
    ["research", Compass, t("Research", "Дослідження")],
    ["lessons", BookOpen, t("Lessons", "Уроки")],
    ["pipeline", Workflow, t("Pipeline", "Конвеєр")],
  ] as const;
  const label = query.isError ? t("Unavailable", "Недоступно") : attention ? t("Review needed", "Потрібна увага")
    : needsDecision ? t("Decision needed", "Потрібне рішення") : pending
    ? t(`${pending} to verify`, `Перевірити · ${pending}`)
    : data?.interface && !data.ready ? t("Browser checks", "Перевірки у браузері")
    : data?.criteria.length || data?.interface ? t("Criteria met", "Критерії виконано")
    : data?.research ? t("Research", "Дослідження") : t("Checks & research", "Перевірки й дослідження");
  const titleLabel = t("Issue review", "Перевірка завдання");
  return <Collapsible open={open} onOpenChange={setOpen} className="@container my-4 min-w-0 rounded-lg border border-border bg-background text-body text-foreground [overflow-wrap:anywhere]">
    <div className="flex items-center gap-1 pr-2">
      <CollapsibleTrigger className="flex min-w-0 flex-1 items-center gap-2 rounded-lg px-3 py-3 text-left hover:bg-muted/50 focus-visible:outline-2 focus-visible:outline-ring">
        <Layers3 aria-hidden className="size-4 shrink-0 text-brand" />
        <span className="font-semibold tracking-tight">{titleLabel}</span>
        <span className={cn("ml-auto text-right text-caption text-muted-foreground", attention && "text-destructive", pending > 0 && !attention && "text-brand")}>{label}</span>
        <ChevronRight className={cn("size-4 shrink-0 text-muted-foreground transition-transform duration-200 ease-ui-out motion-reduce:transition-none", open && "rotate-90")} />
      </CollapsibleTrigger>
      {open && <Button variant="ghost" size="icon-sm" aria-label={t("Refresh", "Оновити")} disabled={query.isFetching || busy && !query.isError} onClick={() => { save.reset(); void query.refetch(); }}><RefreshCw className={cn(query.isFetching && "animate-spin motion-reduce:animate-none")} /></Button>}
    </div>
    <CollapsibleContent keepMounted>
      <Tabs value={tab} onValueChange={(v) => setTab(String(v))} className="gap-0">
        <TabsList aria-label={t("Issue tools", "Інструменти завдання")} variant="line" className="grid h-auto! w-full grid-cols-2 border-b px-2 @min-[490px]:grid-cols-4">
          {tabs.map(([value, Icon, text]) => <TabsTrigger key={value} value={value} className="min-h-8 text-label after:bg-brand data-active:text-brand"><Icon />{text}</TabsTrigger>)}
        </TabsList>
        <div className="min-w-0 p-4">
          {query.isPending && <div role="status" className="flex items-center gap-2"><LoaderCircle className="size-4 animate-spin motion-reduce:animate-none" />{t("Loading…", "Завантаження…")}</div>}
          {(query.isError || save.isError) && <p className="mb-3 text-label text-destructive" role="alert">{save.error?.message ?? t("Could not load. Refresh to try again.", "Не вдалося завантажити. Оновіть і повторіть.")}</p>}
          {data && <div hidden={query.isError}>
            <TabsContent value="acceptance" keepMounted><Acceptance data={data} {...editor} /></TabsContent>
            <TabsContent value="lessons" keepMounted><Lessons key={projectId} projectId={projectId} data={data} {...editor} /></TabsContent>
            <TabsContent value="research" keepMounted>
              <ResearchTab wsId={wsId} visible={open && tab === "research" && !query.isError}
                title={title} state={data.research} prompt={data.prompt} uk={uk} busy={busy} onDelegate={onDelegate}
                run={(request) => send({ action: "flow", request, revision: data.research?.revision ?? 0 })}
                onStart={(mode, brief) => send({ action: "start", mode, brief })}
                onSubmit={(entry) => send({ action: "submit", entry })}
                onReset={() => send({ action: "reset" })} />
            </TabsContent>
            <TabsContent value="pipeline">
              {open && tab === "pipeline" && !query.isError && <>
                <PipelinePanel data={data} wsId={wsId} closed={closed} uk={uk} busy={busy} send={send} />
                <Checks data={data} t={t} />
              </>}
            </TabsContent>
          </div>}
        </div>
      </Tabs>
    </CollapsibleContent>
  </Collapsible>;
}
