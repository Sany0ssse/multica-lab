import { z } from "zod";

const count = z.number().int().nonnegative();
const probe = z.object({
  width: count, height: count, actions: count, assertions: count,
  errors: count, overflow: count, violations: count,
  difference: z.number().min(0).max(1).optional(), tolerance: z.number().min(0).max(0.1),
  frames: count, changes: count, duration: count,
  motion: z.enum(["off", "failed", "passed"]), reduced: z.enum(["off", "failed", "passed"]),
  images: z.array(z.string().min(4).max(140000).regex(/^\/9j\/[A-Za-z0-9+/]+=*$/)).max(3),
});
export const InterfaceSchema = z.object({
  status: z.enum(["queued", "running", "waiting", "cancelled", "passed", "failed"]),
  scope: z.string().optional(), run_id: z.string().optional(), head: z.string().optional(),
  updated: z.string(), reason: z.string().optional(), probes: z.array(probe).max(2).optional(),
}).refine((value) => value.status !== "passed" || Boolean(
  value.run_id && value.scope && value.probes?.length === 2 && value.probes.every((p, index) =>
    p.width === [1366, 390][index] && p.height === [820, 844][index] &&
    p.assertions && !p.overflow && !p.violations && !p.errors &&
    (p.difference == null || p.difference <= p.tolerance) &&
    (p.motion === "off" ? p.images.length === 1 && p.reduced === "off" :
      p.images.length === 3 && p.motion === "passed" && p.reduced !== "failed" &&
      p.frames >= 4 && p.changes > 1 && p.duration > 0)),
));
