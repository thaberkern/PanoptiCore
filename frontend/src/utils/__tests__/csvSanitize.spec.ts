import { describe, expect, it } from "vitest";
import { sanitizeCSVCell } from "../csvSanitize";

describe("sanitizeCSVCell", () => {
  it("neutralizes leading formula injection characters (=, +, -, @)", () => {
    expect(sanitizeCSVCell("=SUM(A1:A2)")).toBe(`"'=SUM(A1:A2)"`);
    expect(sanitizeCSVCell("+cmd|' /C calc'!A0")).toBe(`"'+cmd|' /C calc'!A0"`);
    expect(sanitizeCSVCell("-2+3")).toBe(`"'-2+3"`);
    expect(sanitizeCSVCell("@import")).toBe(`"'@import"`);
  });

  it("escapes double quotes and preserves normal text", () => {
    expect(sanitizeCSVCell('Normal "quoted" text')).toBe(`"Normal ""quoted"" text"`);
    expect(sanitizeCSVCell("")).toBe("");
  });
});
