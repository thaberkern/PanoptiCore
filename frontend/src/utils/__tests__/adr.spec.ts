import { describe, expect, it } from "vitest";
import { ADR_STATUSES, adrStatusColor } from "@/utils/adr";

describe("adrStatusColor", () => {
  it("maps each ADR status to a Harbor status color", () => {
    expect(ADR_STATUSES.map(adrStatusColor)).toEqual(["neutral", "info", "success", "warning", "danger"]);
  });
});
