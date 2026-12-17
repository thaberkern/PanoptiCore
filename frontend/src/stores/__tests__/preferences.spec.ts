import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
import { detectBrowserLocale } from "@/i18n";
import { usePreferencesStore } from "../preferences";

describe("detectBrowserLocale", () => {
  it("selects de-DE for German browser locales", () => {
    expect(detectBrowserLocale(["de-DE", "en-US"])).toBe("de-DE");
    expect(detectBrowserLocale(["de-AT"])).toBe("de-DE");
    expect(detectBrowserLocale(["de"])).toBe("de-DE");
  });

  it("falls back to en-US for English or unsupported locales", () => {
    expect(detectBrowserLocale(["en-GB"])).toBe("en-US");
    expect(detectBrowserLocale(["fr-FR", "es-ES"])).toBe("en-US");
    expect(detectBrowserLocale([])).toBe("en-US");
  });
});

describe("usePreferencesStore", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it("defaults colorScheme to auto and allows switching to light/dark", () => {
    const store = usePreferencesStore();
    expect(store.colorScheme).toBe("auto");

    store.colorScheme = "dark";
    expect(store.colorScheme).toBe("dark");

    store.colorScheme = "light";
    expect(store.colorScheme).toBe("light");
  });

  it("switches between de-DE and en-US", () => {
    const store = usePreferencesStore();
    store.locale = "de-DE";
    expect(store.locale).toBe("de-DE");

    store.locale = "en-US";
    expect(store.locale).toBe("en-US");
  });
});
