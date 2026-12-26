"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useAuthStore } from "@multica/core/auth";
import type { FlowRequest, ResearchFlow, ResearchState } from "@multica/core/issue-pipeline";
import { useCurrentMember } from "@multica/core/permissions";
import { agentListOptions } from "@multica/core/workspace/queries";
import { Bot, Pause, Play, RotateCcw, Square, Users } from "@multica/ui/icons";
import { Button } from "@multica/ui/components/ui/button";
import { ResearchStudio, type ResearchStudioProps } from "./research-studio";
import { Assignment, useStudioAgents } from "./studio-agents";

type Run = (request: FlowRequest) => Promise<boolean>;
type Props = ResearchStudioProps & { wsId: string; run: Run; visible: boolean };
const maxRuns = (count: number) => count === 3 ? 32 : 12;

function AgentSetup({ wsId, uk, count, busy, run, cancel }: {
  wsId: string; uk: boolean; count: number; busy: boolean; run: Run; cancel: () => void;
}) {
  const { options, loading, error } = useStudioAgents(wsId, uk, "research");
  const [contributors, setContributors] = useState<string[]>(() => Array(count).fill(""));
  const [reviewer, setReviewer] = useState("");
  const [fallback, setFallback] = useState("");
  const [decider, setDecider] = useState("");
  const t = (en: string, ua: string) => uk ? ua : en;

  const ids = [...contributors, reviewer, ...(fallback ? [fallback] : [])];
  const ready = !busy && !error && !loading && new Set(ids).size === ids.length &&
    [...ids, ...(decider ? [decider] : [])].every((id) => options.some((a) => a.id === id)) &&
    (!decider || (decider !== reviewer && decider !== fallback));
  const without = (...excluded: string[]) => options.filter((a) => !excluded.includes(a.id));
  const empty = t("Choose an agent", "Виберіть агента");

  return (
    <div className="space-y-3">
      <h3 className="flex items-center gap-2 text-title-sm font-semibold">
        <Users className="size-4 text-brand" aria-hidden />{t("Assign research roles", "Розподіл ролей")}
      </h3>
      <p className="text-label text-muted-foreground">
        {t("Choose your private agents on your own runtimes. Each assignment starts a separate chat. Offline agents may queue.",
          "Виберіть власних приватних агентів на своїх середовищах. Кожне доручення починає окремий чат. Офлайн-агенти можуть чекати в черзі.")}
      </p>
      {error ? (
        <p role="alert">{t("Could not load eligible agents.", "Не вдалося завантажити доступних агентів.")}</p>
      ) : loading ? (
        <p role="status">{t("Loading agents…", "Завантаження агентів…")}</p>
      ) : options.length < count + 1 ? (
        <p role="status" className="text-label">{t("Minimum number of eligible agents", "Мінімальна кількість доступних агентів") + " · " + (count + 1)}</p>
      ) : (
        <>
          <div className="grid gap-3 @md:grid-cols-2">
            {contributors.map((value, i) => (
              <Assignment key={i} name={t("Contributor", "Учасник") + " " + (i + 1)}
                choices={without(...contributors.filter((_, n) => n !== i), reviewer, fallback)}
                value={value} empty={empty} disabled={busy}
                onChange={(id) => setContributors(contributors.map((old, n) => n === i ? id : old))} />
            ))}
            <Assignment name={t("Independent reviewer", "Незалежний рецензент")} choices={without(...contributors, fallback, decider)}
              value={reviewer} empty={empty} disabled={busy} onChange={setReviewer} />
            <Assignment name={t("Reviewer after revision", "Рецензент після доопрацювання")}
              choices={without(...contributors, reviewer, decider)} value={fallback} empty={t("Manual review", "Ручна перевірка")}
              disabled={busy} onChange={setFallback} />
            <Assignment name={t("Decision", "Рішення")} choices={without(reviewer, fallback)} value={decider}
              empty={t("I decide", "Вирішую самостійно")} disabled={busy} onChange={setDecider} />
          </div>
          {!fallback && <p className="text-label text-muted-foreground">
            {t("If changes are requested, you’ll need a new reviewer to finish manually.",
              "Якщо знадобляться зміни, завершіть перевірку вручну з іншим рецензентом.")}
          </p>}
          <p className="text-label text-muted-foreground">
            {t(`Up to ${maxRuns(count)} calls including retries. Normal usage charges apply. Use trusted runtimes only.`,
              `До ${maxRuns(count)} викликів із повторами. Виклики можуть бути платними. Вибирайте лише довірені середовища.`)}
          </p>
        </>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" disabled={busy} onClick={cancel}>{t("Back to manual", "Повернутися до ручного режиму")}</Button>
        <Button type="button" variant="brand" disabled={!ready} onClick={() => {
          if (ready) void run({
            action: "start", contributor_ids: contributors, reviewer_id: reviewer,
            ...(fallback && { fallback_reviewer_id: fallback }),
            ...(decider && { decision_agent_id: decider }),
          });
        }}>
          <Play aria-hidden />{t("Start agent runs", "Запустити агентів")}
        </Button>
      </div>
    </div>
  );
}

function FlowControls({ wsId, flow, state, owner, uk, run, busy }: {
  wsId: string; flow: ResearchFlow; state: ResearchState; owner: boolean; uk: boolean; run: Run; busy: boolean;
}) {
  const [confirm, setConfirm] = useState(false);
  const t = (en: string, ua: string) => uk ? ua : en;
  const { role } = useCurrentMember(wsId);
  const recovery = !owner && (role === "admin" || role === "owner");
  const agents = useQuery({ ...agentListOptions(wsId), enabled: owner });
  const name = (id: string) => agents.data?.find((a) => a.id === id)?.name ?? t("Unavailable", "Недоступно");
  const labels = {
    running: t("Research in progress", "Дослідження триває"),
    paused: t("Paused", "Призупинено"),
    failed: t("Run stopped", "Виконання зупинено"),
    waiting_decision: state.status === "decide" ? t("Decision needed", "Потрібне рішення") : t("Preparing review", "Підготовка перевірки"),
    cancelled: t("Manual mode", "Ручний режим"),
    completed: t("Runs finished", "Агенти завершили роботу"),
  };
  return (
    <div className="space-y-2 border-b border-border pb-3 text-label">
      <div role="status" className="flex flex-wrap items-center gap-2 font-medium">
        <Bot aria-hidden className="size-4 text-brand" />
        {labels[flow.status]}
        <span className="ml-auto font-normal tabular-nums text-muted-foreground">
          {[state.round, t("Calls", "Виклики") + " · " + flow.steps + "/" + maxRuns(flow.contributor_ids.length)].filter(Boolean).join(" · ")}
        </span>
      </div>
      {owner && <details>
        <summary className="cursor-pointer text-muted-foreground">{t("Assigned agents", "Призначені агенти")}</summary>
        <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
          <dt>{t("Contributors", "Учасники")}</dt><dd>{flow.contributor_ids.map(name).join(", ")}</dd>
          <dt>{t("Reviewer", "Рецензент")}</dt><dd>{name(flow.reviewer_id)}</dd>
          {flow.fallback_reviewer_id && <><dt>{t("After revision", "Після змін")}</dt><dd>{name(flow.fallback_reviewer_id)}</dd></>}
          <dt>{t("Decision", "Рішення")}</dt>
          <dd>{flow.decision_agent_id ? name(flow.decision_agent_id) : t("I decide", "Вирішую самостійно")}</dd>
        </dl>
      </details>}
      {flow.error && <p role="alert" className="whitespace-pre-wrap text-destructive">{flow.error}</p>}
      {flow.status === "paused" && <p>{t("The current request may still finish.", "Поточний запит ще може завершитися.")}</p>}
      {recovery && <p>{t("Administrators can stop these runs only if the operator has lost access.",
        "Адміністратори можуть зупинити запуск, лише якщо оператор утратив доступ.")}</p>}
      {!owner && !recovery ? (
        <p>{t("Only the person who started the runs can manage them.", "Керує запуском лише той, хто його розпочав.")}</p>
      ) : confirm ? (
        <div className="space-y-2">
          <p>{t("Stop scheduling and continue manually? An in-flight request may still finish. Late replies will be ignored.",
            "Зупинити запуск і продовжити вручну? Уже надісланий запит може завершитися. Пізню відповідь не буде враховано.")}</p>
          <div className="flex flex-wrap gap-2">
            <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => setConfirm(false)}>{t("Keep running", "Залишити як є")}</Button>
            <Button type="button" size="sm" variant="destructive" disabled={busy} onClick={() => void run({ action: "cancel" })}>{t("Continue manually", "Продовжити вручну")}</Button>
          </div>
        </div>
      ) : (
        <div className="flex flex-wrap gap-2">
          {owner && flow.status === "running" && <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void run({ action: "pause" })}>
            <Pause aria-hidden />{t("Pause", "Призупинити")}
          </Button>}
          {owner && flow.status === "paused" && <Button type="button" size="sm" variant="brand" disabled={busy} onClick={() => void run({ action: "resume" })}>
            <Play aria-hidden />{t("Resume", "Продовжити")}
          </Button>}
          {owner && flow.status === "failed" && flow.can_retry === true && (flow.retries ?? 0) < 2 && (
            <Button type="button" size="sm" variant="brand" disabled={busy} onClick={() => void run({ action: "retry" })}>
              <RotateCcw aria-hidden />{t("Retry", "Повторити")}
            </Button>
          )}
          <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => setConfirm(true)}>
            <Square aria-hidden />{t("Stop agent runs", "Зупинити агентів")}
          </Button>
        </div>
      )}
    </div>
  );
}

export function ResearchTab({ wsId, visible, run, ...props }: Props) {
  const { state, uk, busy } = props;
  const [configure, setConfigure] = useState(false);
  const userId = useAuthStore((s) => s.user?.id);
  const flow = state?.flow;
  const active = flow && flow.status !== "cancelled" && flow.status !== "completed";
  const owner = !!userId && flow?.operator_id === userId;
  const canDecide = owner && flow?.status === "waiting_decision" && state?.status === "decide";

  let automation: ResearchStudioProps["automation"];
  if (state && active) {
    automation = {
      mode: canDecide ? "decision" : "managed",
      panel: visible && <FlowControls wsId={wsId} flow={flow} state={state} owner={owner} uk={uk} run={run} busy={busy} />,
    };
  } else if (state?.revision === 0 && state.status === "collect" && !flow && visible) {
    automation = configure ? {
      mode: "managed",
      panel: <AgentSetup wsId={wsId} uk={uk} count={state.mode === "quick" ? 1 : 3}
        run={async (request) => {
          const saved = await run(request);
          if (saved) setConfigure(false);
          return saved;
        }} busy={busy} cancel={() => setConfigure(false)} />,
    } : {
      mode: "manual",
      panel: <Button type="button" variant="brandSubtle" disabled={busy} onClick={() => setConfigure(true)}>
        <Users aria-hidden />{uk ? "Вибрати агентів" : "Choose agents"}
      </Button>,
    };
  }
  return <ResearchStudio {...props} automation={automation} />;
}
