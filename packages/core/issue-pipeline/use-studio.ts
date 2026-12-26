import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import type { Studio, StudioCommand } from "./studio";

export const studioKeys = {
  all: (wsId: string) => ["issue-studio", wsId] as const,
  issue: (wsId: string, issueId: string, locale: string, projectId: string | null) =>
    [...studioKeys.all(wsId), issueId, locale, projectId] as const,
};

export function useStudio(wsId: string, issueId: string, locale: string, projectId: string | null, open: boolean) {
  const client = useQueryClient();
  const key = studioKeys.issue(wsId, issueId, locale, projectId);
  const query = useQuery({
    queryKey: key,
    enabled: open && Boolean(wsId && issueId),
    queryFn: ({ signal }) => api.issueStudio(wsId, issueId, locale, undefined, signal),
    refetchInterval: ({ state }) => {
      if (["queued", "running"].includes(state.data?.interface?.status ?? "")) return 1800;
      const study = state.data?.research;
      const status = study?.flow?.status;
      const pipeline = state.data?.pipeline?.stage;
      const active = pipeline && ["execute", "review", "rework", "ci"].includes(pipeline);
      return active || status === "running" || (status === "waiting_decision" && study?.status === "verify") ? 3500 : 30000;
    },
    retry: 1,
  });
  const save = useMutation({
    mutationFn: (command: StudioCommand) => api.issueStudio(wsId, issueId, locale, command),
    onMutate: async () => { await client.cancelQueries({ queryKey: key }); },
    onSuccess: async (data) => {
      await client.cancelQueries({ queryKey: key });
      client.setQueryData<Studio>(key, (old) => old && old.version > data.version ? old : data);
      void client.invalidateQueries({
        queryKey: studioKeys.all(wsId),
        predicate: (q) => q.queryKey[2] !== issueId || q.queryKey[3] !== locale || q.queryKey[4] !== projectId,
      });
    },
    onError: () => { void client.invalidateQueries({ queryKey: key }); },
    retry: false,
  });
  return { query, save };
}
