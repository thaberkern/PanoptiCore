import { defineStore } from "pinia";
import { ref, watch } from "vue";
import { detectBrowserLocale, i18n, type SupportedLocale } from "@/i18n";

export type ColorSchemeValue = "light" | "dark" | "auto";

const COLOR_SCHEME_KEY = "panopticore_color_scheme";
const LOCALE_KEY = "panopticore_locale";

function readStoredColorScheme(): ColorSchemeValue {
  if (typeof window === "undefined" || !window.localStorage) return "auto";
  const raw = window.localStorage.getItem(COLOR_SCHEME_KEY);
  if (raw === "light" || raw === "dark" || raw === "auto") return raw;
  return "auto";
}

function readStoredLocale(): SupportedLocale {
  if (typeof window !== "undefined" && window.localStorage) {
    const raw = window.localStorage.getItem(LOCALE_KEY);
    if (raw === "de-DE" || raw === "en-US") return raw;
  }
  return detectBrowserLocale();
}

export function applyColorSchemeToDocument(scheme: ColorSchemeValue, prefersDark: boolean) {
  if (typeof document === "undefined") return;
  const isDark = scheme === "dark" || (scheme === "auto" && prefersDark);
  document.documentElement.classList.toggle("dark", isDark);
  document.documentElement.classList.toggle("light", !isDark);
  document.documentElement.setAttribute("data-mode", isDark ? "dark" : "light");
}

export const usePreferencesStore = defineStore("preferences", () => {
  const colorScheme = ref<ColorSchemeValue>(readStoredColorScheme());
  const locale = ref<SupportedLocale>(readStoredLocale());

  let mediaQuery: MediaQueryList | null = null;

  function syncTheme() {
    const prefersDark = mediaQuery?.matches ?? false;
    applyColorSchemeToDocument(colorScheme.value, prefersDark);
  }

  function syncLocale() {
    i18n.global.locale.value = locale.value;
    if (typeof document !== "undefined") {
      document.documentElement.lang = locale.value;
    }
  }

  function init() {
    if (typeof window !== "undefined" && typeof window.matchMedia === "function") {
      mediaQuery = window.matchMedia("(prefers-color-scheme: dark)");
      mediaQuery.addEventListener("change", syncTheme);
    }
    syncTheme();
    syncLocale();
  }

  watch(colorScheme, (next) => {
    if (typeof window !== "undefined" && window.localStorage) {
      window.localStorage.setItem(COLOR_SCHEME_KEY, next);
    }
    syncTheme();
  });

  watch(locale, (next) => {
    if (typeof window !== "undefined" && window.localStorage) {
      window.localStorage.setItem(LOCALE_KEY, next);
    }
    syncLocale();
  });

  return {
    colorScheme,
    locale,
    init,
  };
});
