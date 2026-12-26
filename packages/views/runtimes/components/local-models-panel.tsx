// Modified by Multica community fork contributors.
"use client";

import { useId, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Cpu,
  Download,
  Loader2,
  Play,
  Plus,
  SlidersHorizontal,
  Square,
  CheckCheck,
} from "@multica/ui/icons";
import { api } from "@multica/core/api";
import { useWorkspaceId } from "@multica/core/hooks";
import {
  localModelKeys,
  localModelsOptions,
  type LocalModel,
} from "@multica/core/runtimes";
import { runtimeKeys } from "@multica/core/runtimes/queries";
import { Button } from "@multica/ui/components/ui/button";
import { Input } from "@multica/ui/components/ui/input";
import { Label } from "@multica/ui/components/ui/label";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@multica/ui/components/ui/dialog";
import { useT } from "../../i18n";
import { cn } from "@multica/ui/lib/utils";

export function LocalModelsPanel() {
  const wsId = useWorkspaceId();
  const qc = useQueryClient();
  const { t } = useT("runtimes");
  const query = useQuery(localModelsOptions(wsId));
  const [editor, setEditor] = useState<LocalModel | "import" | null>(null);
  const action = useMutation({
    mutationFn: async ({
      kind,
      id,
    }: {
      kind: "install" | "start" | "stop" | "check";
      id?: string;
    }) => {
      if (kind === "install") await api.installLocalEngine();
      else if (kind === "start" && id) await api.startLocalModel(id);
      else if (kind === "check" && id) await api.checkLocalModelTools(id);
      else if (id) await api.stopLocalModel(id);
    },
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: localModelKeys.all(wsId) });
      void qc.invalidateQueries({ queryKey: runtimeKeys.all(wsId) });
    },
  });
  if (query.isPending) return null;
  if (!query.isError && query.data?.enabled !== true) {
    return (
      <details className="mb-5 rounded-lg border bg-card px-4 py-3">
        <summary className="cursor-pointer text-body font-medium">
          {t(($) => $.local_models.title)}
        </summary>
        <p className="mt-2 break-words text-caption text-muted-foreground">
          {t(($) => $.local_models.disabled_hint)}
        </p>
      </details>
    );
  }
  if (query.isError)
    return (
      <p role="alert" className="mb-4 text-caption text-destructive">
        {query.error.message}
      </p>
    );
  const engine = query.data?.engine;
  const models = query.data?.models ?? [];
  return (
    <section
      className="mb-6 space-y-3"
      aria-label={t(($) => $.local_models.title)}
    >
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Cpu className="size-4 text-muted-foreground" />
          <h2 className="text-body font-semibold">
            {t(($) => $.local_models.title)}
          </h2>
          <span className="text-caption text-muted-foreground">
            {models.length}
          </span>
        </div>
        <Button size="sm" variant="outline" onClick={() => setEditor("import")}>
          <Plus className="size-3.5" />
          {t(($) => $.local_models.add)}
        </Button>
      </div>
      {!engine?.installed && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-card p-4">
          <p className="text-caption text-muted-foreground">
            {t(($) => $.local_models.engine_hint)}
          </p>
          <Button
            size="sm"
            variant="outline"
            disabled={action.isPending || !engine?.supported}
            onClick={() => action.mutate({ kind: "install" })}
          >
            {action.isPending ? (
              <Loader2 className="size-3.5 animate-spin" />
            ) : (
              <Download className="size-3.5" />
            )}
            {t(($) => $.local_models.install)}
          </Button>
        </div>
      )}
      <p className="text-caption text-muted-foreground">{t(($) => $.local_models.ordinary_hint)}</p>
      {action.isError && (
        <p role="alert" className="text-caption text-destructive">
          {action.error.message}
        </p>
      )}
      {models.length === 0 ? (
        <div className="flex items-start gap-3 rounded-lg border bg-card p-5">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted">
            <Cpu className="size-4 text-muted-foreground" />
          </span>
          <div>
            <p className="text-body font-medium">
              {t(($) => $.local_models.empty)}
            </p>
            <p className="mt-1 max-w-xl text-caption text-muted-foreground">
              {t(($) => $.local_models.hint)}
            </p>
          </div>
        </div>
      ) : (
        <div className="divide-y overflow-hidden rounded-lg border bg-card">
          {models.map((model) => {
            const active =
              model.state === "ready" || model.state === "starting";
            const busy =
              model.state === "starting" || model.state === "stopping";
            return (
              <div key={model.id} className="px-4 py-3.5">
                <div className="flex flex-wrap items-center gap-3">
                  <span className="relative flex size-10 shrink-0 items-center justify-center rounded-lg border bg-background">
                    <Cpu className="size-4 text-muted-foreground" />
                    <span
                      className={cn(
                        "absolute -bottom-0.5 -right-0.5 size-2.5 rounded-full ring-2 ring-card",
                        model.state === "ready"
                          ? "bg-success"
                          : model.state === "error"
                            ? "bg-destructive"
                            : "bg-muted-foreground",
                        busy && "motion-safe:animate-pulse",
                      )}
                    />
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-body font-medium">
                      {model.name}
                    </p>
                    <p className="mt-1 text-caption text-muted-foreground">
                      {(model.bytes / 1024 ** 3).toFixed(1)} GiB · GGUF ·{" "}
                      {model.gpu_layers === 0 ? "CPU" : "GPU"}
                    </p>
                  </div>
                  <span
                    className="text-caption text-muted-foreground"
                    role="status"
                  >
                    {t(($) => $.local_models.states[model.state])}
                    {model.active_requests > 0 &&
                      ` · ${t(($) => $.local_models.busy)}`}
                  </span>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t(($) => $.local_models.settings)}
                    disabled={active || busy}
                    onClick={() => setEditor(model)}
                  >
                    <SlidersHorizontal className="size-4" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t(($) => $.local_models.check_tools)}
                    title={t(($) => $.local_models.check_tools)}
                    disabled={
                      action.isPending ||
                      model.state !== "ready" ||
                      model.active_requests > 0
                    }
                    onClick={() =>
                      action.mutate({ kind: "check", id: model.id })
                    }
                  >
                    <CheckCheck className="size-4" />
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={
                      model.state === "stopping" ||
                      (!active && (action.isPending || !engine?.installed))
                    }
                    onClick={() =>
                      action.mutate({
                        kind: active ? "stop" : "start",
                        id: model.id,
                      })
                    }
                  >
                    {busy ? (
                      <Loader2 className="size-3.5 animate-spin" />
                    ) : active ? (
                      <Square className="size-3.5" />
                    ) : (
                      <Play className="size-3.5" />
                    )}
                    {active
                      ? t(($) => $.local_models.stop)
                      : t(($) => $.local_models.start)}
                  </Button>
                </div>
                {model.error && (
                  <details className="mt-3 text-caption text-destructive">
                    <summary className="cursor-pointer">
                      {t(($) => $.local_models.error_details)}
                    </summary>
                    <pre className="mt-2 max-h-40 overflow-auto whitespace-pre-wrap break-all text-micro">
                      {model.error}
                    </pre>
                  </details>
                )}
                {model.tool_check && (
                  <p
                    className={cn(
                      "mt-2 text-caption",
                      model.tool_check.passed
                        ? "text-muted-foreground"
                        : "text-destructive",
                    )}
                  >
                    {model.tool_check.passed
                      ? t(($) => $.local_models.check_passed)
                      : t(($) => $.local_models.check_failed)}
                  </p>
                )}
              </div>
            );
          })}
        </div>
      )}
      {models.length > 0 && (
        <p className="text-caption text-muted-foreground">
          {t(($) => $.local_models.agent_hint)}
        </p>
      )}
      {editor && (
        <LocalModelEditor
          model={editor === "import" ? null : editor}
          onClose={() => setEditor(null)}
        />
      )}
    </section>
  );
}

function LocalModelEditor({
  model,
  onClose,
}: {
  model: LocalModel | null;
  onClose: () => void;
}) {
  const { t } = useT("runtimes");
  const wsId = useWorkspaceId();
  const qc = useQueryClient();
  const id = useId();
  const [name, setName] = useState(model?.name ?? "");
  const [file, setFile] = useState<File | null>(null);
  const [context, setContext] = useState(String(model?.context_size ?? 8192));
  const [gpu, setGpu] = useState(model ? model.gpu_layers !== 0 : false);
  const [progress, setProgress] = useState(0);
  const abort = useRef<AbortController | null>(null);
  const save = useMutation({
    mutationFn: async () => {
      if (model)
        return api.updateLocalModel(model.id, {
          name: name.trim(),
          context_size: Number(context),
          gpu_layers: gpu ? model.gpu_layers || -1 : 0,
        });
      if (!file) throw new Error(t(($) => $.local_models.select_file));
      abort.current = new AbortController();
      setProgress(0);
      const imported = await api.importLocalModel(
        name.trim(),
        file,
        abort.current.signal,
        setProgress,
      );
      return api.updateLocalModel(imported.id, {
        name: imported.name,
        context_size: Number(context),
        gpu_layers: gpu ? -1 : 0,
      });
    },
    onSuccess: () => onClose(),
    onSettled: () => {
      abort.current = null;
      void qc.invalidateQueries({ queryKey: localModelKeys.all(wsId) });
      void qc.invalidateQueries({ queryKey: runtimeKeys.all(wsId) });
    },
  });
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending) onClose();
      }}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>
            {model
              ? t(($) => $.local_models.settings)
              : t(($) => $.local_models.add)}
          </DialogTitle>
          <DialogDescription>
            {t(($) => $.local_models.ownership)}
          </DialogDescription>
        </DialogHeader>
        <form
          id={id}
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <div className="space-y-2">
            <Label htmlFor={`${id}-name`}>
              {t(($) => $.local_models.name)}
            </Label>
            <Input
              id={`${id}-name`}
              value={name}
              maxLength={160}
              required
              disabled={save.isPending}
              onChange={(e) => setName(e.target.value)}
            />
          </div>
          {!model && (
            <div className="space-y-2">
              <Label htmlFor={`${id}-file`}>
                {t(($) => $.local_models.file)}
              </Label>
              <Input
                id={`${id}-file`}
                type="file"
                accept=".gguf"
                required
                disabled={save.isPending}
                onChange={(e) => {
                  const next = e.target.files?.[0] ?? null;
                  setFile(next);
                  if (next && !name) setName(next.name.replace(/\.gguf$/i, ""));
                }}
              />
            </div>
          )}
          <div className="space-y-2">
            <Label htmlFor={`${id}-context`}>
              {t(($) => $.local_models.context)}
            </Label>
            <Input
              id={`${id}-context`}
              type="number"
              min={1024}
              max={131072}
              step={1}
              value={context}
              required
              disabled={save.isPending}
              onChange={(e) => setContext(e.target.value)}
            />
          </div>
          <label className="flex items-center gap-2 text-caption">
            <input
              type="checkbox"
              checked={gpu}
              disabled={save.isPending}
              onChange={(e) => setGpu(e.target.checked)}
            />
            {t(($) => $.local_models.gpu)}
          </label>
          {save.isError && (
            <p role="alert" className="text-caption text-destructive">
              {save.error.message}
            </p>
          )}
          {save.isPending && (
            <div
              role="status"
              className="space-y-2 text-caption text-muted-foreground"
            >
              <p>
                {t(($) => $.local_models.importing)}{" "}
                {Math.round(progress * 100)}%
              </p>
              <progress
                className="h-1.5 w-full accent-primary"
                max={1}
                value={progress}
                aria-label={t(($) => $.local_models.importing)}
              />
            </div>
          )}
        </form>
        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => {
              if (save.isPending) abort.current?.abort();
              else onClose();
            }}
          >
            {t(($) => $.local_models.cancel)}
          </Button>
          <Button
            type="submit"
            form={id}
            disabled={save.isPending || !name.trim() || (!model && !file)}
          >
            {save.isPending && <Loader2 className="size-3.5 animate-spin" />}
            {model
              ? t(($) => $.local_models.save)
              : t(($) => $.local_models.import)}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
