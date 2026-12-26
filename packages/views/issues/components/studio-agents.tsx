"use client";

import { useQuery } from "@tanstack/react-query";
import { isAgentRuntimeBound } from "@multica/core/agents";
import { canAssignAgentToIssue, useCurrentMember } from "@multica/core/permissions";
import { runtimeListOptions } from "@multica/core/runtimes/queries";
import { agentListOptions } from "@multica/core/workspace/queries";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@multica/ui/components/ui/select";

type Choice = { id: string; label: string };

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
    label: agent.name + (agent.runtime_availability === "offline" ? uk ? " · Не в мережі" : " · Offline" : ""),
  }));
  return {
    options,
    userId: member.userId,
    error: !member.userId || member.isError || agents.isError || (research && runtimes.isError),
    loading: member.isLoading || agents.isPending || (research && runtimes.isPending),
  };
}

export function Assignment({ name, choices, value, onChange, disabled, empty }: {
  name: string;
  choices: Choice[];
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
  empty: string;
}) {
  const options = [{ value: "", label: empty }, ...choices.map(({ id, label }) => ({ label, value: id }))];
  return (
    <div className="min-w-0 space-y-1">
      <div className="text-label font-medium">{name}</div>
      <Select items={options} disabled={disabled} value={options.some((item) => item.value === value) ? value : ""}
        onValueChange={(next) => onChange(next ?? "")}>
        <SelectTrigger aria-label={name} className="w-full min-w-0">
          <SelectValue className="truncate" />
        </SelectTrigger>
        <SelectContent>
          {options.map((item) => <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>)}
        </SelectContent>
      </Select>
    </div>
  );
}
