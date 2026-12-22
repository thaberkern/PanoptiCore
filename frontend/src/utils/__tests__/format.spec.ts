import { describe, expect, it } from "vitest";
import { formatDate } from "@/utils/format";

describe("formatDate", () => {
  it("localizes plain dates without shifting the day", () => {
    expect(formatDate("2026-06-02", "de-DE")).toBe("02.06.2026");
    expect(formatDate("2026-06-02", "en-US")).toBe("06/02/2026");
  });

  it("keeps missing and unreadable values visible", () => {
    expect(formatDate(null, "de-DE")).toBe("—");
    expect(formatDate("Q3", "de-DE")).toBe("Q3");
  });
});
