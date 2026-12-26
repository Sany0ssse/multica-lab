"use client";

import { useState } from "react";
import { CircleCheck, LoaderCircle, Monitor, XCircle } from "@multica/ui/icons";
import type { Studio, StudioAction } from "@multica/core/issue-pipeline";
import { Button } from "@multica/ui/components/ui/button";
import { cn } from "@multica/ui/lib/utils";

type Props = {
  data: Studio;
  t: (en: string, ua: string) => string;
  busy: boolean;
  send: (action: StudioAction) => Promise<boolean>;
};

export function InterfaceResults({ data, t, busy, send }: Props) {
  const [confirm, setConfirm] = useState(false);
  const check = data.interface;
  const stale = Boolean(check?.scope && check.scope !== data.scope);
  const running = check?.status === "queued" || check?.status === "running";
  const locked = ["execute", "review", "rework", "ci"].includes(data.pipeline?.stage ?? "");
  const passed = check?.status === "passed" && !stale;
  const failing = check?.status === "failed" || stale;
  const reasons: Record<string, string> = {
    plan: t("Check the staged build and plan.", "Перевірте тестову збірку та план."),
    head: t("Stage the build for the current linked commit.", "Підготуйте збірку для поточного коміту."),
    runner: t("Check Node, Chromium and the static build.", "Перевірте Node, Chromium і статичну збірку."),
    baseline: t("A reference image is missing.", "Немає еталонного знімка."),
    timeout: t("The run timed out. Try again.", "Час перевірки вичерпано. Повторіть запуск."),
    incomplete: t("The run produced incomplete measurements.", "Не вдалося отримати всі вимірювання."),
    access: t("Issue access changed.", "Змінився доступ до завдання."),
    checks: t("Inspect the failed checks below.", "Перегляньте помилки нижче."),
  };
  const labels = {
    waiting: t("Waiting for CI", "Очікування CI"), queued: t("Queued", "У черзі"),
    running: t("Testing…", "Перевіряємо…"), cancelled: t("Cancelled", "Скасовано"),
    passed: t("Passed", "Пройдено"), failed: t("Failed", "Не пройдено"),
  };
  const Icon = running ? LoaderCircle : passed ? CircleCheck : failing ? XCircle : Monitor;
  const states = [t("Before", "До"), t("During", "Під час"), t("After", "Після")];
  const title = t("Browser checks", "Перевірки у браузері");
  if (!data.interface_available && !check) return <details className="mt-4 border-t pt-3 text-label">
    <summary className="cursor-pointer font-medium">{title}</summary>
    <p className="mt-2 text-muted-foreground">{t("An operator can attach a static preview and a test plan for this issue. See docs/browser-checks.md.", "Оператор може додати тестову збірку й план для цього завдання. Див. docs/browser-checks.md.")}</p>
  </details>;
  return <section aria-label={title} className="mt-4 space-y-3 border-t pt-3 text-label">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h4 className="flex items-center gap-2 font-semibold"><Monitor className="size-4" />{title}</h4>
      {check && <span role="status" className={cn("flex items-center gap-1.5 font-medium", passed && "text-success", failing && "text-destructive")}>
        <Icon className={cn("size-4", running && "motion-safe:animate-spin")} />
        {stale ? t("Outdated", "Застаріло") : labels[check.status]}
      </span>}
    </div>
    {!check && <p className="text-muted-foreground">{t(
      "Test the staged preview on desktop and mobile. This will require a passing run to complete this issue. Members can see captured images.",
      "Перевірте збірку на широкому й мобільному екранах. Після запуску завершення завдання вимагатиме успішної перевірки. Учасники бачитимуть знімки.",
    )}</p>}
    {stale ? <p>{t("The issue or commit changed. Run again.", "Завдання або коміт змінилися. Запустіть повторно.")}</p>
      : check?.reason && <p className="text-destructive">{reasons[check.reason]}</p>}
    <div className="grid gap-3 @min-[540px]:grid-cols-2">
      {check?.probes?.map((p) => {
        const error = p.errors || p.violations || p.overflow || (p.difference ?? 0) > p.tolerance || p.motion === "failed" || p.reduced === "failed";
        return <article key={p.width} className="min-w-0 overflow-hidden rounded-lg border">
          <div className="flex items-center justify-between gap-2 px-3 py-2">
            <strong>{p.width > 600 ? t("Desktop", "Комп’ютер") : t("Mobile", "Телефон")}</strong>
            <span className="text-caption tabular-nums text-muted-foreground">{p.width} × {p.height}</span>
          </div>
          <div className="flex gap-1 bg-muted/50 p-1.5">
            {p.images.map((image, i) => <a key={i} className="flex min-w-0 flex-1 flex-col items-center gap-1 rounded hover:bg-muted" download={`preview-${p.width}-${i + 1}.jpg`} href={`data:image/jpeg;base64,${image}`}>
              <img src={`data:image/jpeg;base64,${image}`} className="h-28 w-full rounded object-contain" alt={`${p.width} × ${p.height} · ${states[i]}`} />
              <span className="text-caption text-muted-foreground">{p.images.length === 1 ? t("Preview", "Знімок") : states[i]}</span>
            </a>)}
          </div>
          <dl className="space-y-1.5 px-3 py-2 text-caption tabular-nums">
            {[
              [t("Browser", "Браузер"), t(`Actions ${p.actions} · Checks ${p.assertions}`, `Дій ${p.actions} · перевірок ${p.assertions}`)],
              [t("Layout", "Макет"), p.overflow ? t(`${p.overflow}px overflow`, `Переповнення ${p.overflow}px`) : t("Fits viewport", "У межах екрана")],
              ...(p.difference == null ? [] : [[t("Pixel change", "Змінені пікселі"), `${(p.difference * 100).toFixed(2)}% / ${(p.tolerance * 100).toFixed(2)}%`]]),
              ...(p.motion === "off" ? [] : [[t("Motion", "Анімація"), `${labels[p.motion]} · ${p.frames} ${t("frames", "кадрів")} · ${p.duration} ${t("ms", "мс")}`]]),
              ...(p.reduced === "off" ? [] : [[t("Reduced motion", "Менше руху"), labels[p.reduced]]]),
            ].map(([label, value]) => <div key={label} className="flex flex-wrap justify-between gap-x-2">
              <dt className="text-muted-foreground">{label}</dt><dd>{value}</dd>
            </div>)}
            {Boolean(error) && <div className="text-destructive"><dt>{labels.failed}</dt>
              <dd>{t(`Errors ${p.errors} · Layout failures ${p.violations}`, `Помилок ${p.errors} · відхилень макета ${p.violations}`)}</dd></div>}
          </dl>
        </article>;
      })}
    </div>
    {check?.probes && <p className="text-caption text-muted-foreground">Chromium · {check.head && <code>{check.head.slice(0, 8)} · </code>}
      <time dateTime={check.updated}>{check.updated.slice(0, 16).replace("T", " ")} UTC</time></p>}
    {locked ? <p className="text-caption text-muted-foreground">{t("The running pipeline controls these checks.", "Перевірками керує активний конвеєр.")}</p>
    : <div className="flex flex-wrap items-center gap-2">
      {running ? <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void send({ action: "interface_cancel" })}>{t("Cancel checks", "Скасувати перевірки")}</Button>
      : <>
        {data.interface_available && !confirm && <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void send({ action: "interface_run" })}>
          {check ? t("Run again", "Запустити знову") : t("Require & run checks", "Зробити обов’язковими й запустити")}
        </Button>}
        {check && <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => setConfirm(!confirm)}>{confirm ? t("Cancel", "Скасувати") : t("Remove requirement", "Прибрати вимогу")}</Button>}
        {confirm && <Button type="button" size="sm" variant="destructive" disabled={busy} onClick={async () => { if (await send({ action: "interface_disable" })) setConfirm(false); }}>{t("Remove checks and evidence", "Прибрати перевірки й докази")}</Button>}
      </>}
    </div>}
  </section>;
}
