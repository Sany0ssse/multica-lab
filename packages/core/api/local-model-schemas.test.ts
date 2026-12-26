import { describe, expect, it } from "vitest";
import { LocalModelsSchema, LocalModelSchema } from "./local-model-schemas";

describe("local model API boundary", () => {
  it("accepts a disabled installation without engine details", () => {
    expect(LocalModelsSchema.parse({ enabled: false, models: [] })).toEqual({
      enabled: false,
      models: [],
    });
  });
  it("rejects malformed identities and states instead of offering them as working models", () => {
    expect(
      LocalModelSchema.safeParse({ id: "../../outside", state: "ready" })
        .success,
    ).toBe(false);
    expect(
      LocalModelsSchema.safeParse({ enabled: true, models: null }).success,
    ).toBe(false);
    expect(
      LocalModelsSchema.safeParse({
        enabled: true,
        engine: { installed: "yes" },
        models: [],
      }).success,
    ).toBe(false);
  });
});
