import { queryOptions } from "@tanstack/react-query";
import { api } from "../api";
export type {
  LocalModel,
  LocalModels,
  LocalEngine,
} from "../api/local-model-schemas";

export const localModelKeys = {
  all: (workspaceId: string) => ["local-models", workspaceId] as const,
};
export function localModelsOptions(workspaceId: string) {
  return queryOptions({
    queryKey: localModelKeys.all(workspaceId),
    queryFn: () => api.listLocalModels(),
    enabled: !!workspaceId,
    refetchInterval: (query) => query.state.data?.enabled ? 3000 : false,
  });
}
