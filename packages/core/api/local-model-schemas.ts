import { z } from "zod";

export const LocalToolCheckSchema = z.object({
  passed: z.boolean(),
  checked_at: z.string(),
  error: z.string().optional(),
});

export const LocalModelSchema = z.object({
  id: z.string().uuid(),
  workspace_id: z.string(),
  owner_id: z.string(),
  name: z.string(),
  sha256: z.string().regex(/^[a-f0-9]{64}$/),
  bytes: z.number().nonnegative(),
  created_at: z.string(),
  enabled: z.boolean(),
  context_size: z.number().int(),
  gpu_layers: z.number().int(),
  runtime_id: z.string().optional(),
  state: z.enum(["stopped", "starting", "ready", "stopping", "error"]),
  error: z.string().optional(),
  pid: z.number().int().optional(),
  active_requests: z.number().int().nonnegative().default(0),
  tool_check: LocalToolCheckSchema.optional(),
});
export const LocalEngineSchema = z.object({
  installed: z.boolean(),
  supported: z.boolean(),
  version: z.string(),
  platform: z.string(),
});
export const LocalModelsSchema = z.object({
  enabled: z.boolean(),
  engine: LocalEngineSchema.optional(),
  models: z.array(LocalModelSchema),
});
export const LocalModelStartSchema = z.object({ accepted: z.literal(true) });
export const LocalModelUploadSchema = z.object({
  id: z.string().uuid(),
  offset: z.number().int().nonnegative(),
  bytes: z.number().int().positive(),
  chunk_bytes: z
    .number()
    .int()
    .min(1)
    .max(4 * 1024 * 1024),
});
export type LocalModel = z.infer<typeof LocalModelSchema>;
export type LocalModels = z.infer<typeof LocalModelsSchema>;
export type LocalEngine = z.infer<typeof LocalEngineSchema>;
export type LocalModelUpload = z.infer<typeof LocalModelUploadSchema>;
export type LocalToolCheck = z.infer<typeof LocalToolCheckSchema>;
