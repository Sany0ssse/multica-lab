"use client";

import { useQuery } from "@tanstack/react-query";
import { isAgentRuntimeBound } from "@multica/core/agents";
import { canAssignAgentToIssue, useCurrentMember } from "@multica/core/permissions";
import { runtimeListOptions } from "@multica/core/runtimes/queries";
import { agentListOptions } from "@multica/core/workspace/queries";
export { Assignment } from "./studio-agents-select";

export function useStudioAgents(wsId: string, uk: boolean, purpose: "research" | "pipeline") {
  const member = useCurrentMember(wsId);
  const research = purpose === "research";
  const agents = useQuery({ ...agentListOptions(wsId), enabled: !!member.userId });
  const runtimes = useQuery({ ...runtimeListOptions(wsId, "me"), enabled: !!member.userId && research });
  const owned = new Set((runtimes.data ?? []).filter((runtime) =>
    runtime.workspace_id === wsId && runtime.owner_id === member.userId,
  ).map((runtime) => runtime.id));
  const options = (agents.data ?? []).filter((agent) =>
    agent.workspace_id === wsId && !agent.archived_at && isAgentRuntimeBound(agent) &&
    canAssignAgentToIssue(agent, member).allowed && (!research ||
      (agent.owner_id === member.userId && agent.permission_mode === "private" && owned.has(agent.runtime_id))),
  ).map((agent) => ({
    id: agent.id,
    offline: agent.runtime_availability === "offline",
    label: agent.name + (agent.runtime_availability === "offline" ? uk ? " · Не в мережі" : " · Offline" : ""),
  }));
  return {
    options,
    userId: member.userId,
    error: !member.userId || member.isError || agents.isError || (research && runtimes.isError),
    loading: member.isLoading || agents.isPending || (research && runtimes.isPending),
  };
}
