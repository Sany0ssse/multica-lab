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
import { ResearchRoster, maxRuns, teams } from "./research-roster";
import { useStudioAgents } from "./studio-agents";

type Run = (request: FlowRequest) => Promise<boolean>;
type Props = ResearchStudioProps & { wsId: string; run: Run; visible: boolean };
function AgentSetup({ wsId, uk, ...props }: {
  wsId: string; uk: boolean; count: number; busy: boolean; run: Run; cancel: () => void;
}) {
  const { options, loading, error } = useStudioAgents(wsId, uk, "research");
  return <ResearchRoster {...props} uk={uk} options={options} loading={loading} error={error} />;
}

function FlowControls({ wsId, flow, state, owner, uk, run, busy }: {
  wsId: string; flow: ResearchFlow; state: ResearchState; owner: boolean; uk: boolean; run: Run; busy: boolean;
}) {
  const [confirm, setConfirm] = useState(false);
  const t = (en: string, ua: string) => uk ? ua : en;
  const { role } = useCurrentMember(wsId);
  const recovery = !owner && (role === "admin" || role === "owner");
  const legacy = flow.contributor_ids.length === 3;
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
        {legacy ? t("Previous research plan", "Попередній план дослідження") : labels[flow.status]}
        <span className="ml-auto font-normal tabular-nums text-muted-foreground">
          {[state.round, t("Calls", "Виклики") + " · " + flow.steps + "/" + maxRuns(flow.contributor_ids.length)].filter(Boolean).join(" · ")}
        </span>
      </div>
      {owner && <details>
        <summary className="cursor-pointer text-muted-foreground">{t("Assigned agents", "Призначені агенти")}</summary>
        <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
          {flow.contributor_ids.length === 18 ? teams.map((team, i) => (
            <div className="contents" key={team}>
              <dt>{t("Team ", "Команда ") + team}</dt>
              <dd>{flow.contributor_ids.slice(i * 3, i * 3 + 3).map(name).join(", ")}</dd>
            </div>
          )) : <><dt>{t("Contributors", "Учасники")}</dt><dd>{flow.contributor_ids.map(name).join(", ")}</dd></>}
          {flow.synthesis_agent_id && <><dt>{t("Synthesis", "Підсумки")}</dt><dd>{name(flow.synthesis_agent_id)}</dd></>}
          <dt>{t("Reviewer", "Рецензент")}</dt><dd>{name(flow.reviewer_id)}</dd>
          {flow.fallback_reviewer_id && <><dt>{t("After revision", "Після змін")}</dt><dd>{name(flow.fallback_reviewer_id)}</dd></>}
          <dt>{t("Decision", "Рішення")}</dt>
          <dd>{flow.decision_agent_id ? name(flow.decision_agent_id) : t("I decide", "Вирішую самостійно")}</dd>
        </dl>
      </details>}
      {!legacy && flow.error && <p role="alert" className="whitespace-pre-wrap text-destructive">{flow.error}</p>}
      {flow.status === "paused" && <p>{t("The current request may still finish.", "Поточний запит ще може завершитися.")}</p>}
      {recovery && <p>{t("Administrators can stop these runs only if the operator has lost access.",
        "Адміністратори можуть зупинити запуск, лише якщо оператор утратив доступ.")}</p>}
      {!owner && !recovery ? (
        <p>{t("Only the person who started the runs can manage them.", "Керує запуском лише той, хто його розпочав.")}</p>
      ) : confirm ? (
        <div className="space-y-2">
          <p>{legacy ? t("Stop this older plan? Its history will remain available.", "Зупинити попередній план? Історія залишиться доступною.")
            : t("Stop scheduling and continue manually? An in-flight request may still finish. Late replies will be ignored.",
            "Зупинити запуск і продовжити вручну? Уже надісланий запит може завершитися. Пізню відповідь не буде враховано.")}</p>
          <div className="flex flex-wrap gap-2">
            <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => setConfirm(false)}>{t("Keep running", "Залишити як є")}</Button>
            <Button type="button" size="sm" variant="destructive" disabled={busy} onClick={() => void run({ action: "cancel" })}>
              {legacy ? t("Stop previous plan", "Зупинити попередній план") : t("Continue manually", "Продовжити вручну")}
            </Button>
          </div>
        </div>
      ) : (
        <div className="flex flex-wrap gap-2">
          {owner && !legacy && flow.status === "running" && <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void run({ action: "pause" })}>
            <Pause aria-hidden />{t("Pause", "Призупинити")}
          </Button>}
          {owner && !legacy && flow.status === "paused" && <Button type="button" size="sm" variant="brand" disabled={busy} onClick={() => void run({ action: "resume" })}>
            <Play aria-hidden />{t("Resume", "Продовжити")}
          </Button>}
          {owner && !legacy && flow.status === "failed" && flow.can_retry === true && (flow.retries ?? 0) < 2 && (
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
  const canDecide = owner && flow?.contributor_ids.length !== 3 && flow?.status === "waiting_decision" && state?.status === "decide";

  let automation: ResearchStudioProps["automation"];
  if (state && active) {
    automation = {
      mode: canDecide ? "decision" : "managed",
      panel: visible && <FlowControls wsId={wsId} flow={flow} state={state} owner={owner} uk={uk} run={run} busy={busy} />,
    };
  } else if (state?.revision === 0 && state.status === "collect" && !flow && visible) {
    automation = configure ? {
      mode: "managed",
      panel: <AgentSetup key={state.mode} wsId={wsId} uk={uk} count={state.mode === "quick" ? 1 : 18}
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
