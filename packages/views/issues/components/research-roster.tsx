"use client";

import { useState } from "react";
import type { FlowRequest } from "@multica/core/issue-pipeline";
import { Play, Users } from "@multica/ui/icons";
import { Button } from "@multica/ui/components/ui/button";
import { Assignment, type Choice } from "./studio-agents-select";

export const maxRuns = (count: number) => count === 1 ? 12 : 32;
export const teams = ["A", "B", "C", "D", "E", "F"];

export function ResearchRoster({ options: available, loading, error, uk, count, busy, run, cancel }: {
  options: Choice[]; loading: boolean; error: boolean; uk: boolean; count: number; busy: boolean;
  run: (request: FlowRequest) => Promise<boolean>; cancel: () => void;
}) {
  const options = [...available].sort((a, b) => Number(!!a.offline) - Number(!!b.offline));
  const [contributors, setContributors] = useState<string[]>(() => Array(count).fill(""));
  const [lead, setLead] = useState("");
  const [reviewer, setReviewer] = useState("");
  const [fallback, setFallback] = useState("");
  const [decider, setDecider] = useState("");
  const t = (en: string, ua: string) => uk ? ua : en;

  const full = count === 18;
  const minimum = full ? 20 : 2;
  const ids = [...contributors, reviewer, ...(full ? [lead] : []), ...(fallback ? [fallback] : []),
    ...(full && decider ? [decider] : [])];
  const complete = !busy && !error && !loading && new Set(ids).size === ids.length &&
    [...ids, ...(decider ? [decider] : [])].every((id) => options.some((a) => a.id === id)) &&
    (!decider || (decider !== reviewer && decider !== fallback));
  const [reviewed, setReviewed] = useState("");
  const roster = JSON.stringify([contributors, lead, reviewer, fallback, decider]);
  const ready = complete && (!full || reviewed === roster);
  const without = (...excluded: string[]) => options.filter((a) => !excluded.includes(a.id));
  const empty = t("Choose an agent", "Виберіть агента");
  const eligible = new Set(options.map((a) => a.id));
  const assigned = contributors.filter((id) => eligible.has(id)).length;
  function fillRequired() {
    const remaining = without(...ids).map((a) => a.id);
    const keepOrFill = (id: string) => eligible.has(id) ? id : remaining.shift() ?? "";
    setContributors(contributors.map(keepOrFill));
    setLead(keepOrFill(lead));
    setReviewer(keepOrFill(reviewer));
    if (!eligible.has(fallback)) setFallback("");
    if (!eligible.has(decider)) setDecider("");
    setReviewed("");
  }
  const investigator = (index: number, label: string) => (
    <Assignment key={index} name={label}
      choices={without(...contributors.filter((_, n) => n !== index), reviewer, fallback, lead, full ? decider : "")}
      value={contributors[index] ?? ""} empty={empty} disabled={busy}
      onChange={(id) => setContributors(contributors.map((old, n) => n === index ? id : old))} />
  );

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
      ) : options.length < minimum ? (
        <p role="status" className="text-label">{t(
          `${options.length} of ${minimum} required agents available. Add ${minimum - options.length} or continue manually.`,
          `Доступно ${options.length} з ${minimum} потрібних агентів. Додайте ще ${minimum - options.length} або продовжте вручну.`)}</p>
      ) : (
        <>
          {full && (
            <div className="space-y-2">
              <p className="text-label text-muted-foreground">{t(
                "Each team needs three new investigators. Reserve separate agents for summaries and review. Filling the roster does not start any runs.",
                "Кожній команді потрібні троє нових дослідників. Для підсумків і перевірки виберіть окремих агентів. Заповнення списку не запускає агентів.")}</p>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span role="status" className="text-label tabular-nums">
                  {t(`${assigned}/18 investigators · ${options.length} available`, `${assigned}/18 дослідників · доступно агентів ${options.length}`)}
                </span>
                <Button type="button" size="sm" variant="outline" disabled={busy || complete} onClick={fillRequired}>
                  {t("Fill required roles", "Заповнити обов’язкові ролі")}
                </Button>
              </div>
              {teams.map((team, group) => (
                <fieldset key={team} className="min-w-0 border-t border-border pt-1.5">
                  <legend className="pr-2 text-label font-medium">{t("Team ", "Команда ") + team}</legend>
                  <div className="grid gap-2 @sm:grid-cols-3">
                    {[0, 1, 2].map((slot) => investigator(group * 3 + slot, team + (slot + 1)))}
                  </div>
                </fieldset>
              ))}
              {options.length < minimum + Number(!!fallback) + Number(!!decider) && (
                <p role="alert" className="text-label text-destructive">{t(
                  "Free an optional role or add another private agent to finish the roster.",
                  "Звільніть необов’язкову роль або додайте приватного агента для обов’язкових ролей.")}</p>
              )}
            </div>
          )}
          <div className="grid gap-3 @md:grid-cols-2">
            {full ? <Assignment name={t("Synthesis lead", "Автор підсумків")} choices={without(...contributors, reviewer, fallback, decider)}
              value={lead} empty={empty} disabled={busy} onChange={setLead} /> : investigator(0, t("Contributor 1", "Учасник 1"))}
            <Assignment name={t("Independent reviewer", "Незалежний рецензент")} choices={without(...contributors, lead, fallback, decider)}
              value={reviewer} empty={empty} disabled={busy} onChange={setReviewer} />
            <Assignment name={t("Reviewer after revision", "Рецензент після доопрацювання")}
              choices={without(...contributors, lead, reviewer, decider)} value={fallback} empty={t("Manual review", "Ручна перевірка")}
              disabled={busy} onChange={setFallback} />
            <Assignment name={t("Decision", "Рішення")} choices={without(reviewer, fallback, lead, ...(full ? contributors : []))} value={decider}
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
          {full && <label className="flex items-start gap-2 text-label">
            <input type="checkbox" className="mt-0.5 accent-brand" disabled={!complete} checked={reviewed === roster}
              onChange={(e) => setReviewed(e.target.checked ? roster : "")} />
            {t("I checked all six teams and the separate review roles.", "Підтверджую склад шести команд і окремі ролі для перевірки.")}
          </label>}
        </>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" disabled={busy} onClick={cancel}>{t("Back to manual", "Повернутися до ручного режиму")}</Button>
        <Button type="button" variant="brand" disabled={!ready} onClick={() => {
          if (ready) void run({
            action: "start", contributor_ids: contributors, reviewer_id: reviewer,
            ...(full && { synthesis_agent_id: lead }),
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
