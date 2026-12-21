import { describe, expect, it } from "vitest";
import { LIFECYCLE_PHASES, lifecycleColor } from "@/utils/lifecycle";

describe("lifecycleColor", () => {
  it("maps every lifecycle phase to a Harbor status color", () => {
    expect(LIFECYCLE_PHASES.map(lifecycleColor)).toEqual(["info", "info", "success", "warning", "danger"]);
  });

  it("falls back to neutral for unknown phases", () => {
    expect(lifecycleColor("Unknown")).toBe("neutral");
    expect(lifecycleColor(undefined)).toBe("neutral");
  });
});
