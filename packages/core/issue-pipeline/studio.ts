import { InterfaceSchema } from "./interface";
import { z } from "zod";

const required = z.string().trim().min(1);
export const ResearchFlowSchema = z.object({
  status: z.enum(["running", "paused", "waiting_decision", "failed", "cancelled", "completed"]),
  operator_id: required,
  contributor_ids: z.array(required).max(18),
  synthesis_agent_id: required.nullish(),
  reviewer_id: required,
  fallback_reviewer_id: z.string().nullish(),
  decision_agent_id: z.string().nullish(),
  task_id: z.string().nullish(),
  error: z.string().nullish(),
  steps: z.number().int().nonnegative(),
  retries: z.number().int().nonnegative().optional(),
  can_retry: z.boolean().optional(),
}).refine((flow) => {
  const ids = [...flow.contributor_ids];
  // A three-person roster is historical data. It stays readable for
  // review and cancellation, never as a template for a new run.
  if (ids.length === 18) {
    if (!flow.synthesis_agent_id) return false;
    ids.push(flow.synthesis_agent_id);
    if (flow.decision_agent_id) ids.push(flow.decision_agent_id);
  } else {
    if (![1, 3].includes(ids.length) || flow.synthesis_agent_id) return false;
    if (flow.decision_agent_id && !ids.includes(flow.decision_agent_id)) ids.push(flow.decision_agent_id);
  }
  ids.push(flow.reviewer_id);
  if (flow.fallback_reviewer_id) ids.push(flow.fallback_reviewer_id);
  return new Set(ids.map((id) => id.toLowerCase())).size === ids.length;
});
export type ResearchFlow = z.infer<typeof ResearchFlowSchema>;
export type FlowRequest = {
  action: "start";
  contributor_ids: string[];
  synthesis_agent_id?: string;
  reviewer_id: string;
  fallback_reviewer_id?: string;
  decision_agent_id?: string;
} | { action: "pause" | "resume" | "cancel" | "retry" | "advance" };

export const ResearchEntrySchema = z.object({
  kind: z.string(), round: z.string(), author: z.string(), text: z.string(),
  evidence: z.string(), choice: z.string(), verdict: z.string(),
});
export type ResearchEntry = z.infer<typeof ResearchEntrySchema>;
export const ResearchSchema = z.object({
  mode: z.enum(["quick", "full"]), brief: z.string(),
  entries: z.array(ResearchEntrySchema),
  status: z.enum(["collect", "synthesize", "decide", "verify", "audit", "approved", "unresolved"]),
  round: z.string(), revision: z.number().int().nonnegative(),
  flow: ResearchFlowSchema.nullish(),
}).refine(({ mode, flow }) => !flow || (mode === "quick") === (flow.contributor_ids.length === 1));
export type ResearchState = z.infer<typeof ResearchSchema>;
const criterion = z.object({
  id: required, text: required, result: z.enum(["open", "pass", "fail"]),
  evidence: z.string(), scope: z.string(), at: z.string(),
}).refine((item) => item.result === "open" || Boolean(item.evidence.trim() && item.scope.trim()));
const lesson = z.object({
  id: required, project_id: required, text: required, evidence: required, approved: z.boolean(),
});
export const PipelineSchema = z.object({
  stage: z.enum(["execute", "review", "rework", "ci", "needs_human", "done", "cancelled"]),
  executor_id: required, reviewer_id: required, fixer_id: required, operator_id: required,
  task_id: z.string().nullish(), reason: z.string().nullish(),
  attempt: z.number().int().nonnegative(), evidence: z.string().nullish(),
  started_at: required, wait_since: z.string().nullish(),
});
export type Pipeline = z.infer<typeof PipelineSchema>;
export const StudioSchema = z.object({
  interface_available: z.boolean().optional(),
  interface: InterfaceSchema.optional(),
  can_manage_lessons: z.boolean().optional(),
  version: z.number().int().nonnegative(), scope: required,
  criteria: z.array(criterion), lessons: z.array(lesson), research: ResearchSchema.nullable(),
  prompt: z.string(), ready: z.boolean(),
  pipeline: PipelineSchema.nullish(),
  library: z.array(lesson.extend({ approved: z.literal(true), issue_id: required, number: z.number(), title: z.string() })),
  ci: z.object({
    status: z.enum(["unlinked", "pending", "passed", "failed", "stale"]),
    pulls: z.array(z.object({
      number: z.number(), repo: z.string(), head: z.string(), status: z.string(),
      checks: z.array(z.object({ name: z.string(), status: z.string() })),
    })),
  }),
}).refine(({ ci, criteria, scope, ready, interface: browser }) => {
  const valid = !browser || (browser.status === "passed" && browser.scope === scope);
  if (ready !== (valid && criteria.every((c) => c.result === "pass" && c.scope === scope))) return false;
  if (!ci.pulls.length) return ci.status === "unlinked";
  if (ci.status === "unlinked") return false;
  const expected = ["failed", "stale", "pending"].find((status) =>
    ci.pulls.some((pr) => pr.status === status)) ?? "passed";
  return ci.status === expected && ci.pulls.every((pr) => {
    if (pr.status !== "passed") return ["pending", "failed", "stale"].includes(pr.status);
    return Boolean(pr.head.trim()) && pr.checks.some((c) => c.status === "passed") &&
      pr.checks.every((c) => Boolean(c.name.trim()) && ["passed", "skipped", "neutral"].includes(c.status));
  });
});
export type Studio = z.infer<typeof StudioSchema>;
export type StudioAction =
  | { action: "interface_run" | "interface_cancel" | "interface_disable" }
  | { action: "pipeline_start"; executor_id: string; reviewer_id: string; fixer_id: string }
  | { action: "pipeline_retry" | "pipeline_cancel" }
  | { action: "flow"; request: FlowRequest; revision: number }
  | { action: "start"; mode: ResearchState["mode"]; brief: string }
  | { action: "submit"; entry: ResearchEntry }
  | { action: "reset" }
  | { action: "add"; text: string }
  | { action: "evaluate"; id: string; result: "pass" | "fail"; evidence: string }
  | { action: "remove" | "approve" | "forget"; id: string }
  | { action: "propose"; text: string; evidence: string };
export type StudioCommand = StudioAction & { version: number; scope: string };
