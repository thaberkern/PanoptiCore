import { describe, expect, it } from "vitest";
import { safeRedirect } from "../redirect";

describe("safeRedirect", () => {
  it("keeps internal paths", () => {
    expect(safeRedirect("/inventory?filter=x", "/")).toBe("/inventory?filter=x");
  });
  it.each([undefined, ["/a"], "https://example.org", "//example.org", "/\\example.org", "/login", "/password?x=1"])(
    "falls back for %s",
    (raw) => expect(safeRedirect(raw, "/")).toBe("/"),
  );
});
