import { describe, expect, it } from "vitest";
import { i18n } from "@/i18n";

function keysOf(value: unknown, prefix = ""): string[] {
  if (typeof value !== "object" || value === null) return [prefix];
  return Object.entries(value).flatMap(([key, child]) => keysOf(child, prefix ? `${prefix}.${key}` : key));
}

describe("messages", () => {
  it("has the same keys in German and English", () => {
    const { "de-DE": de, "en-US": en } = i18n.global.messages.value;
    expect(keysOf(de).sort()).toEqual(keysOf(en).sort());
  });
});
