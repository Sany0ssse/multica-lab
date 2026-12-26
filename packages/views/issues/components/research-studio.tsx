"use client";

import { useId, useRef, useState, type FormEvent, type ReactNode } from "react";
import {
  ArrowRight, Check, ChevronRight, CircleCheck, CircleHelp, Copy, GitMerge,
  ListChecks, RotateCcw, Scan, Send,
} from "@multica/ui/icons";
import type { ResearchEntry, ResearchState } from "@multica/core/issue-pipeline";
import { isImeComposing } from "@multica/core/utils";
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription,
  AlertDialogFooter, AlertDialogHeader, AlertDialogTitle, AlertDialogTrigger,
} from "@multica/ui/components/ui/alert-dialog";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
import { Textarea } from "@multica/ui/components/ui/textarea";
import { cn } from "@multica/ui/lib/utils";

type Mode = ResearchState["mode"];
export interface ResearchStudioProps {
  state: ResearchState | null;
  prompt: string;
  title: string;
  uk: boolean;
  busy: boolean;
  onStart: (mode: Mode, brief: string) => Promise<boolean>;
  onSubmit: (entry: ResearchEntry) => Promise<boolean>;
  onReset: () => Promise<boolean>;
  onDelegate?: (prompt: string) => void;
  automation?: { panel: ReactNode; mode: "manual" | "decision" | "managed" };
}

function copy(uk: boolean) {
  const t = (en: string, ua: string) => uk ? ua : en;
  return {
    title: t("Research plan", "План дослідження"),
    mode: t("Research mode", "Режим дослідження"),
    quick: t("Quick", "Швидкий"),
    full: t("Full", "Повний"),
    briefTitle: t("Question", "Питання"),
    modeLabel: t("mode", "режим"),
    quickHint: t("Two approaches, one contributor each. A new reviewer checks the decision in two stages.",
      "Два підходи, по одному учаснику на кожен. Новий рецензент перевірить рішення у два етапи."),
    fullHint: t("Six teams of three use 18 different investigators. Agent runs need at least 20 agents including a separate lead and reviewer.",
      "Шість команд по троє — 18 різних дослідників. Для автоматичного запуску потрібно щонайменше 20 агентів разом з окремим автором підсумків і рецензентом."),
    brief: t("Research question", "Питання дослідження"),
    briefHint: t("What should be compared? Include constraints and success criteria.",
      "Що потрібно порівняти? Додайте обмеження та критерії успіху."),
    start: t("Start research", "Почати дослідження"),
    manual: t("Start manually. You can choose agents before the first finding.", "Почніть у ручному режимі. До першого внеску можна вибрати агентів."),
    help: t("How it works", "Як це працює"),
    guide: t("Start each contribution in a clean conversation. In full mode each investigator contributes once. A separate lead summarizes each team. Choose an approach or test a combination. A fresh reviewer checks the outcome first, then the reasoning.",
      "Для кожного внеску відкрийте чистий діалог. У повному режимі кожен дослідник бере участь один раз. Окремий автор узагальнює висновки команд. Виберіть підхід або перевірте поєднання. Новий рецензент спочатку перевіряє результат, потім обґрунтування."),
    fullSummary: t("Ask a separate lead to summarize this team. Name the distinct approach on the first line.",
      "Доручіть підсумок окремому автору, який не брав участі у зборі. У першому рядку дайте підходу унікальну назву."),
    lead: t("Synthesis lead", "Автор підсумків"),
    legacy: t("This earlier study reused investigators. Its history stays available here. Stop any active runs, then reset to start a new study.",
      "Цей попередній план передбачав повторну участь дослідників. Історію можна переглянути нижче. Для нового дослідження зупиніть активний запуск і скиньте план."),
    shortcut: t("Ctrl / ⌘ + Enter saves the current step.", "Ctrl / ⌘ + Enter зберігає поточний крок."),
    progress: t("Research stages", "Етапи дослідження"),
    team: t("Team", "Команда"),
    round: t("Approach", "Підхід"),
    collect: t("Finding", "Висновок"),
    synthesize: t("Team summary", "Підсумок команди"),
    decide: t("Decision", "Рішення"),
    verify: t("Independent review", "Незалежна перевірка"),
    audit: t("Evidence audit", "Перевірка доказів"),
    approved: t("Decision approved", "Рішення схвалено"),
    approvedHint: t("Approval records the decision. Implementation is a separate step.",
      "Схвалення фіксує рішення. Реалізацію потрібно розпочати окремо."),
    unresolved: t("Needs a human decision", "Потрібне рішення людини"),
    unresolvedHint: t("Two reviews requested changes. See the latest objections below.",
      "Після двох запитів на доопрацювання дослідження зупинено. Нижче наведено останні зауваження."),
    instructions: {
      collect: t("Give the prompt to a contributor in a clean conversation. Record their reply below.",
        "Надішліть завдання учаснику в чистому діалозі. Запишіть відповідь нижче."),
      synthesize: t("Ask one contributor to summarize this team’s findings. Name the distinct approach on the first line.",
        "Доручіть одному з учасників узагальнити висновки команди. У першому рядку дайте підходу унікальну назву."),
      decide: t("Compare the evidence and choose an approach. Test any combination before selecting it.",
        "Зіставте докази й виберіть підхід. Якщо поєднуєте підходи, спершу перевірте їх разом."),
      verify: t("Use a new reviewer in a clean conversation. Share only this prompt, without the alternatives or reasoning.",
        "Передайте новому рецензенту в чистому діалозі лише це завдання без альтернатив і обґрунтування."),
      audit: t("Send this prompt to the same reviewer in the same conversation. Record their check of the alternatives and evidence.",
        "У тому самому діалозі надішліть завдання рецензенту, який перевіряв результат. Запишіть його оцінку альтернатив і доказів."),
    },
    preview: t("View prompt", "Показати завдання"),
    prompt: t("Agent prompt", "Завдання для агента"),
    copy: t("Copy prompt", "Копіювати завдання"),
    copied: t("Copied", "Скопійовано"),
    manualCopy: t("Clipboard unavailable. Select and copy the prompt below.", "Скопіюйте текст завдання нижче вручну."),
    delegate: t("Draft agent task", "Створити чернетку для агента"),
    author: t("Contributor", "Учасник"),
    reviewer: t("Reviewer", "Рецензент"),
    decider: t("Decision by", "Автор рішення"),
    authorHint: t("Name or agent ID", "Ім’я або ID агента"),
    duplicate: t("Choose a different participant.", "Виберіть іншого учасника."),
    repeated: t("Give this approach a distinct name on the first line.", "Дайте підходу унікальну назву в першому рядку."),
    outcome: t("Proposed outcome", "Запропонований результат"),
    outcomeHint: t("Include sources. Omit the approach letter and save the comparison for the next field.",
      "Додайте джерела без літери підходу. Порівняння викладіть у наступному полі."),
    evidence: t("Evidence", "Докази"),
    evidenceHint: t("Source, observation or test result", "Джерело, спостереження або результат тесту"),
    comparisonHint: t("Begin with +A to support A or -A to challenge it. Use the letter of any earlier approach, then a space and your evidence.",
      "Почніть із +A на підтвердження A або -A на спростування. Можна вказати літеру будь-якого попереднього підходу. Після пробілу додайте докази."),
    rationale: t("Rationale and evidence", "Обґрунтування та докази"),
    review: t("Review", "Оцінка"),
    verdict: t("Verdict", "Висновок рецензента"),
    accept: t("Accept", "Схвалити"),
    revise: t("Request revision", "На доопрацювання"),
    revision: t("Revise the decision", "Доопрацюйте рішення"),
    revisionHint: t("Change the choice, outcome or reasoning before resubmitting.", "Змініть вибір, результат або обґрунтування перед повторним поданням."),
    lastAttempt: t("Another revision request ends this study for human review.", "Ще один запит на доопрацювання зупинить дослідження для розгляду людиною."),
    choose: t("Select an approach", "Виберіть підхід"),
    combine: t("Tested combination", "Перевірене поєднання"),
    history: t("Research history", "Історія дослідження"),
    save: {
      collect: t("Save finding", "Зберегти висновок"),
      synthesize: t("Save approach", "Зберегти підхід"),
      decide: t("Save decision", "Зберегти рішення"),
      verify: t("Save review", "Зберегти оцінку"),
      audit: t("Save audit", "Зберегти перевірку"),
    },
    failed: t("Couldn’t save. Check the current step and try again.", "Не вдалося зберегти. Перевірте поточний крок і спробуйте ще раз."),
    reset: t("Reset", "Скинути"),
    resetTitle: t("Discard this research?", "Видалити це дослідження?"),
    resetBody: t("This deletes the research question and all recorded replies. Saved lessons are kept.",
      "Питання та всі записи дослідження буде видалено. Збережені уроки залишаться."),
    confirm: t("Delete research", "Видалити дослідження"),
    cancel: t("Cancel", "Скасувати"),
  };
}
type Labels = ReturnType<typeof copy>;
type Step = keyof Labels["save"];

const disclosure = "flex cursor-pointer list-none items-center gap-1.5 rounded-md py-1.5 text-label font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-brand [&::-webkit-details-marker]:hidden [[open]>&>svg]:rotate-90";
const field = "grid min-w-0 gap-1.5 text-label font-medium";
const area = "max-h-64 resize-y font-normal focus-visible:border-brand focus-visible:ring-brand/15";
const option = "flex min-w-0 cursor-pointer items-center gap-2 rounded-md px-2.5 py-2 transition-colors hover:bg-surface-hover has-checked:bg-brand/10 has-checked:font-medium has-checked:text-brand has-focus-visible:ring-2 has-focus-visible:ring-brand";
const normalize = (value: string) => value.trim().replace(/\s+/g, " ").toLowerCase();
const firstLine = (entry: ResearchEntry) => entry.text.trim().split(/[\r\n\u2028\u2029]/, 1)[0]?.trim() ?? "";

function DisclosureArrow() {
  return <ChevronRight aria-hidden className="size-3.5 shrink-0 motion-safe:transition-transform" />;
}

function Progress({ state, mode, l }: { state: ResearchState | null; mode: Mode; l: Labels }) {
  const rounds = mode === "quick" ? ["A", "B"] : ["A", "B", "C", "D", "E", "F"];
  const steps = [
    ...rounds.map((key) => ({ key, label: l.team + " " + key, Icon: null })),
    { key: "decide", label: l.decide, Icon: GitMerge },
    { key: "verify", label: l.verify, Icon: Scan },
    { key: "audit", label: l.audit, Icon: ListChecks },
  ];
  const active = state?.status === "approved" ? steps.length
    : steps.findIndex(({ key }) => key === (state?.round || (state?.status === "unresolved" ? state.entries.at(-1)?.kind : state?.status)));
  return (
    <ol aria-label={l.progress} className="flex items-center py-1">
      {steps.map(({ key, label, Icon }, i) => (
        <li key={key} title={label} aria-current={i === active ? "step" : undefined}
          className={cn("flex items-center", i > 0 && "min-w-0 flex-1")}>
          {i > 0 && <span className={cn("mx-0.5 h-px flex-1 transition-colors @sm:mx-1.5", i <= active ? "bg-brand/55" : "bg-border")} />}
          <span className="sr-only">{label}</span>
          <span aria-hidden className={cn("flex size-6 shrink-0 items-center justify-center rounded-full border text-caption font-medium transition-colors @sm:size-7",
            i === active ? "border-brand bg-brand text-brand-foreground ring-3 ring-brand/10"
              : i < active ? "border-brand/25 bg-brand/10 text-brand" : "border-border text-muted-foreground")}>
            {Icon ? <Icon className="size-3.5" /> : key}
          </span>
        </li>
      ))}
    </ol>
  );
}

function AgentPrompt({ prompt, onDelegate, l, disabled }: Pick<ResearchStudioProps, "prompt" | "onDelegate"> & { l: Labels; disabled: boolean }) {
  const [copied, setCopied] = useState<boolean | null>(null);
  const preview = useRef<HTMLDetailsElement>(null);
  async function copyPrompt() {
    try {
      await navigator.clipboard.writeText(prompt);
      setCopied(true);
    } catch {
      setCopied(false);
      if (preview.current) {
        preview.current.open = true;
        preview.current.querySelector("textarea")?.select();
      }
    }
  }
  if (!prompt.trim()) return null;
  return (
    <div className="space-y-1">
      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" size="sm" variant="outline" disabled={disabled} onClick={copyPrompt}>
          {copied ? <Check aria-hidden /> : <Copy aria-hidden />}
          <span aria-live="polite">{copied ? l.copied : l.copy}</span>
        </Button>
        {onDelegate && <Button type="button" size="sm" variant="ghost" disabled={disabled} onClick={() => onDelegate(prompt)}>
          <Send aria-hidden />{l.delegate}
        </Button>}
      </div>
      <details ref={preview}>
        <summary className={disclosure}><DisclosureArrow />{l.preview}</summary>
        {copied === false && <p role="status" className="mb-2 text-label">{l.manualCopy}</p>}
        <Textarea readOnly aria-label={l.prompt} value={prompt} className={cn(area, "max-h-56 bg-muted/40 font-mono text-caption md:text-label")} />
      </details>
    </div>
  );
}

function EntryBody({ entry, l }: { entry: ResearchEntry; l: Labels }) {
  return (
    <div className="space-y-2 border-l-2 border-brand/30 pl-3 text-body whitespace-pre-wrap">
      <p>{entry.text}</p>
      <p className="text-label text-muted-foreground"><span className="mr-2 font-medium text-foreground">{l.evidence}</span>{" "}{entry.evidence}</p>
    </div>
  );
}

function History({ entries, l }: { entries: ResearchEntry[]; l: Labels }) {
  if (!entries.length) return null;
  const kinds: Record<string, string> = { collect: l.collect, synthesize: l.synthesize, decide: l.decide, verify: l.verify, audit: l.audit };
  return (
    <details className="border-t border-border pt-2">
      <summary className={disclosure}><DisclosureArrow />{l.history}<span className="font-normal tabular-nums">{entries.length}</span></summary>
      <ol className="divide-y divide-border pl-2 @sm:pl-5">
        {entries.map((entry, i) => (
          <li key={i} className="py-2">
            <details>
              <summary className={disclosure}>
                <DisclosureArrow />
                <span>{[entry.round, kinds[entry.kind] ?? entry.kind, entry.choice, entry.author,
                  entry.verdict === "revise" ? l.revise : entry.verdict === "accept" ? l.accept : ""].filter(Boolean).join(" · ")}</span>
              </summary>
              <EntryBody entry={entry} l={l} />
            </details>
          </li>
        )).reverse()}
      </ol>
    </details>
  );
}

function Actions({ label, valid, disabled, l }: { label: string; valid: boolean; disabled: boolean; l: Labels }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <details className="min-w-0 text-label text-muted-foreground open:basis-full">
        <summary className={disclosure}><CircleHelp className="size-3.5" aria-hidden />{l.help}</summary>
        <p className="max-w-prose py-1">{l.guide}</p>
        <p>{l.shortcut}</p>
      </details>
      <Button variant="brand" type="submit" className="ml-auto" aria-keyshortcuts="Control+Enter Meta+Enter" disabled={!valid || disabled}>
        {label}<ArrowRight aria-hidden />
      </Button>
    </div>
  );
}

function ResearchForm({ children, submit }: { children: ReactNode; submit: () => void }) {
  function handle(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    event.stopPropagation();
    submit();
  }
  return (
    <form className="space-y-4" onSubmit={handle} onKeyDown={(event) => {
      if (isImeComposing(event)) return;
      if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
        event.preventDefault();
        event.stopPropagation();
        event.currentTarget.requestSubmit();
      }
    }}>{children}</form>
  );
}

type FormContext = { l: Labels; disabled: boolean; save: (task: () => Promise<boolean>) => void };

function NewStudy({ title, onStart, l, disabled, save }: Pick<ResearchStudioProps, "title" | "onStart"> & FormContext) {
  const [mode, setMode] = useState<Mode>("quick");
  const [brief, setBrief] = useState(title);
  const valid = !!brief.trim() && brief.length <= 8000;
  return (
    <ResearchForm submit={() => { if (valid) save(() => onStart(mode, brief.trim())); }}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-title-sm font-semibold">{l.title}</h3>
        <fieldset disabled={disabled} className="flex rounded-lg bg-muted/75 p-0.5 text-label">
          <legend className="sr-only">{l.mode}</legend>
          {(["quick", "full"] as const).map((value) => (
            <label key={value} className={cn(option, "px-3 py-1.5 has-checked:bg-surface has-checked:shadow-surface")}>
              <input type="radio" name="mode" className="sr-only" checked={mode === value} onChange={() => setMode(value)} />
              {l[value]}
            </label>
          ))}
        </fieldset>
      </div>
      <Progress mode={mode} state={null} l={l} />
      <p className="text-label text-muted-foreground" aria-live="polite">{mode === "quick" ? l.quickHint : l.fullHint}</p>
      <label className={field}>
        {l.brief}
        <Textarea required disabled={disabled} maxLength={8000} value={brief} placeholder={l.briefHint}
          className={cn(area, "min-h-28")} onChange={(e) => setBrief(e.target.value)} />
      </label>
      <p className="text-label text-muted-foreground">{l.manual}</p>
      <Actions label={l.start} valid={valid} disabled={disabled} l={l} />
    </ResearchForm>
  );
}

function Comparison({ approaches, choice, onChange, l }: {
  approaches: ResearchEntry[];
  choice: string;
  onChange: (choice: string) => void;
  l: Labels;
}) {
  return (
    <fieldset className="min-w-0">
      <legend className="mb-1.5 text-label font-medium">{l.choose}</legend>
      <div className="divide-y divide-border">
        {[...approaches, null].map((entry) => {
          const key = entry?.round ?? "S";
          return (
            <div key={key} className="py-1">
              <label className={cn(option, "text-body")}>
                <input type="radio" name="choice" value={key} checked={choice === key} className="shrink-0 accent-brand"
                  onChange={() => onChange(key)} />
                <span className="min-w-4 font-medium">{key}</span>
                <span className="line-clamp-2 min-w-0">{entry ? firstLine(entry) : l.combine}</span>
              </label>
              {entry && <details className="ml-7">
                <summary className={disclosure}><DisclosureArrow />{l.evidence}</summary>
                <EntryBody entry={entry} l={l} />
              </details>}
            </div>
          );
        })}
      </div>
    </fieldset>
  );
}

type ReplyProps = Pick<ResearchStudioProps, "prompt" | "onSubmit" | "onDelegate"> & FormContext & {
  state: ResearchState;
  stage: Step;
  decision?: ResearchEntry;
};

function Reply({ state, stage, prompt, onDelegate, decision, onSubmit, disabled, save, l }: ReplyProps) {
  const { entries, round } = state;
  const contributors = entries.filter((entry) => entry.kind === "collect" && entry.round === round);
  const approaches = entries.filter((entry) => entry.kind === "synthesize");
  const summary = stage === "synthesize";
  const deciding = stage === "decide";
  const reviewing = stage === "verify" || stage === "audit";
  const revision = deciding ? decision : undefined;
  const previous = entries.at(-1);
  const full = state.mode === "full";
  const [author, setAuthor] = useState(summary ? (full ? approaches.at(-1) : contributors[0])?.author ?? ""
    : stage === "audit" ? previous?.author ?? "" : revision?.author ?? "");
  const [text, setText] = useState(revision?.text ?? "");
  const [evidence, setEvidence] = useState(revision?.evidence ?? "");
  const [choice, setChoice] = useState(revision?.choice ?? "");
  const [verdict, setVerdict] = useState("");
  const hintId = useId();
  const entry: ResearchEntry = { kind: stage, round, author: author.trim(), text: text.trim(), evidence: evidence.trim(), choice, verdict };
  const existing = stage === "verify" || (full && stage === "collect") ? entries
    : stage === "collect" ? contributors
    : full && summary ? entries.filter((entry) => entry.kind === "collect")
    : full && deciding ? entries.filter((entry) => entry.kind !== "decide") : [];
  const duplicate = existing.some((item) => normalize(item.author) === normalize(author));
  const repeated = summary && approaches.some((item) => normalize(firstLine(item)) === normalize(firstLine(entry)));
  const compare = summary && round !== "A";
  const prefix = !compare || (/^[+-][A-F] \s*\S/.test(entry.evidence) && approaches.some((item) => item.round === entry.evidence[1]));
  const unchanged = !!revision && choice === revision.choice
    && normalize(entry.text) === normalize(revision.text) && normalize(entry.evidence) === normalize(revision.evidence);
  const valid = !!(entry.author && entry.text && entry.evidence && !duplicate && !repeated && prefix
    && (!deciding || (choice && !unchanged)) && (!reviewing || verdict));
  const count = stage === "collect" ? (contributors.length + 1) + "/" + (state.mode === "quick" ? 1 : 3)
    : stage === "verify" ? "1/2" : stage === "audit" ? "2/2" : "";
  const heading = [round && l.team + " " + round, revision ? l.revision : l[stage], count].filter(Boolean).join(" · ");

  return (
    <ResearchForm submit={() => { if (valid) save(() => onSubmit(entry)); }}>
      <div className="space-y-1">
        <h3 className="text-title-sm font-semibold" aria-live="polite">{heading}</h3>
        <p className="text-label text-muted-foreground">{full && summary ? l.fullSummary : l.instructions[stage]}</p>
      </div>
      <AgentPrompt prompt={prompt} onDelegate={stage === "audit" ? undefined : onDelegate} disabled={disabled} l={l} />
      {revision && previous && <EntryBody entry={previous} l={l} />}
      <fieldset className="min-w-0 space-y-3" disabled={disabled}>
        {deciding && <Comparison approaches={approaches} choice={choice} onChange={setChoice} l={l} />}
        <div className="grid gap-3 @md:grid-cols-2">
          <div className="min-w-0 space-y-1">
            <label className={field}>
              {reviewing ? l.reviewer : deciding ? l.decider : summary && full ? l.lead : l.author}
              {summary && !full ? (
                <select required value={author} onChange={(e) => setAuthor(e.target.value)}
                  className="h-8 min-w-0 rounded-lg border border-input bg-surface px-2 text-body font-normal focus-visible:outline-brand">
                  {contributors.map((item) => <option key={item.author} value={item.author}>{item.author}</option>)}
                </select>
              ) : (
                <Input required maxLength={80} value={author} readOnly={stage === "audit"} placeholder={l.authorHint}
                  aria-invalid={duplicate} className="font-normal read-only:bg-muted/50 focus-visible:border-brand focus-visible:ring-brand/15"
                  onChange={(e) => setAuthor(e.target.value)} />
              )}
            </label>
            {duplicate && <p role="alert" className="text-caption text-destructive">{l.duplicate}</p>}
          </div>
          {reviewing && (
            <fieldset className="min-w-0 text-label">
              <legend className="mb-1.5 font-medium">{l.verdict}</legend>
              <div className="flex flex-wrap gap-1">
                {(["accept", "revise"] as const).map((value) => (
                  <label className={cn(option, "px-2 py-1.5")} key={value}>
                    <input type="radio" name="verdict" value={value} className="accent-brand" checked={verdict === value}
                      onChange={() => setVerdict(value)} />
                    {l[value]}
                  </label>
                ))}
              </div>
            </fieldset>
          )}
        </div>
        {verdict === "revise" && entries.some((item) => item.verdict === "revise") && (
          <p role="status" className="text-label font-medium">{l.lastAttempt}</p>
        )}
        <label className={field}>
          {reviewing ? l.review : deciding ? l.outcome : summary ? l.round : l.collect}
          <Textarea required maxLength={8000} className={cn(area, "min-h-24")} value={text} aria-invalid={repeated}
            placeholder={deciding ? l.outcomeHint : undefined} onChange={(e) => setText(e.target.value)} />
        </label>
        {repeated && <p role="alert" className="text-caption text-destructive">{l.repeated}</p>}
        <label className={field}>
          {deciding ? l.rationale : l.evidence}
          <Textarea required maxLength={4000} className={area} value={evidence} placeholder={l.evidenceHint}
            aria-describedby={compare ? hintId : undefined} aria-invalid={!!entry.evidence && !prefix}
            onChange={(e) => setEvidence(e.target.value)} />
        </label>
        {compare && <p id={hintId} className="text-caption text-muted-foreground">{l.comparisonHint}</p>}
        {unchanged && <p role="status" className="text-label text-muted-foreground">{l.revisionHint}</p>}
      </fieldset>
      <Actions label={l.save[stage]} valid={valid} disabled={disabled} l={l} />
    </ResearchForm>
  );
}

function StudyStep({ state, uk, title, prompt, busy, onStart, onSubmit, onReset, onDelegate, automation }: ResearchStudioProps) {
  const l = copy(uk);
  const lock = useRef(false);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const disabled = busy || pending;
  async function save(task: () => Promise<boolean>) {
    if (busy || lock.current) return;
    lock.current = true;
    setPending(true);
    setFailed(false);
    try {
      // A successful write replaces this keyed step once its server revision arrives.
      if (await task()) return;
    } catch {
      // Keep the draft and let the caller display any specific server error.
    }
    lock.current = false;
    setPending(false);
    setFailed(true);
  }
  const context = { save, disabled, l };
  const error = failed && <p role="alert" className="text-label text-destructive">{l.failed}</p>;
  if (!state) return <><NewStudy {...context} title={title} onStart={onStart} />{error}</>;

  const decision = state.entries.findLast((entry) => entry.kind === "decide");
  const latest = state.entries.at(-1);
  const { status } = state;
  const approved = status === "approved";
  const legacy = state.mode === "full" && (state.flow?.contributor_ids.length === 3 ||
    state.entries.some((entry, i) => entry.kind === "collect" && state.entries.some((other, j) =>
      i !== j && normalize(entry.author) === normalize(other.author))));
  const outcome = approved ? decision : latest;
  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-x-3">
        <details className="min-w-0 flex-1">
          <summary className={disclosure}><DisclosureArrow />{l.briefTitle + " · " + l[state.mode] + " " + l.modeLabel}</summary>
          <p className="max-h-48 overflow-auto py-1 whitespace-pre-wrap">{state.brief}</p>
        </details>
        {(!automation || automation.mode === "manual") && <AlertDialog open={confirm} onOpenChange={(open) => {
          if (!disabled) { setFailed(false); setConfirm(open); }
        }}>
          <AlertDialogTrigger render={<Button type="button" size="sm" variant="ghost" className="text-muted-foreground" disabled={disabled} />}>
            <RotateCcw aria-hidden />{l.reset}
          </AlertDialogTrigger>
          <AlertDialogContent className="max-w-[calc(100%-2rem)]">
            <AlertDialogHeader>
              <AlertDialogTitle>{l.resetTitle}</AlertDialogTitle>
              <AlertDialogDescription>{l.resetBody}</AlertDialogDescription>
            </AlertDialogHeader>
            {confirm && error}
            <AlertDialogFooter>
              <AlertDialogCancel disabled={disabled}>{l.cancel}</AlertDialogCancel>
              <AlertDialogAction variant="destructive" disabled={disabled} onClick={() => save(onReset)}>{l.confirm}</AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>}
      </div>
      <Progress state={state} mode={state.mode} l={l} />
      {automation?.panel}
      {legacy && <p role="status" className="text-label text-muted-foreground">{l.legacy}</p>}
      {status === "approved" || status === "unresolved" ? (
        <section className="space-y-3" aria-label={l[status]}>
          <h3 className="flex items-center gap-2 text-title-sm font-semibold">
            {approved && <CircleCheck className="size-5 text-brand" aria-hidden />}
            {[l[status], approved && decision?.choice].filter(Boolean).join(" · ")}
          </h3>
          <p className="text-label text-muted-foreground">{approved ? l.approvedHint : l.unresolvedHint}</p>
          {outcome && <EntryBody entry={outcome} l={l} />}
        </section>
      ) : legacy ? null : (
        <div hidden={automation?.mode === "managed"}>
          <Reply {...context} state={state} stage={status} decision={decision} prompt={prompt}
            onSubmit={onSubmit} onDelegate={onDelegate} />
        </div>
      )}
      {!confirm && error}
      <History entries={state.entries} l={l} />
    </>
  );
}

export function ResearchStudio(props: ResearchStudioProps) {
  return (
    <section className="@container min-w-0 space-y-4 text-body text-foreground [overflow-wrap:anywhere]" aria-busy={props.busy}>
      <StudyStep key={props.state?.revision ?? "new"} {...props} />
    </section>
  );
}

