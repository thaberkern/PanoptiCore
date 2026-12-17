import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { apiClient } from "@/api/client";

export type AuthProviderMode = "local" | "oidc";
export type UserRole = "Viewer" | "Contributor" | "Architect" | "Admin";

export interface AuthPrincipal {
  userId: string;
  email: string;
  displayName: string;
  roles: UserRole[];
}

const STORAGE_KEY = "panopticore_session";

/**
 * Checks whether a JWT's `exp` claim is in the past (with a 5-second clock-skew buffer).
 * Returns false for non-JWT tokens (e.g. opaque tokens in tests).
 */
export function isTokenExpired(token: string | null, nowSeconds = Date.now() / 1000): boolean {
  if (!token) return true;
  const parts = token.split(".");
  if (parts.length !== 3) return false;
  try {
    const base64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    const json = atob(base64);
    const payload = JSON.parse(json) as { exp?: number };
    if (typeof payload.exp !== "number") return false;
    return payload.exp <= nowSeconds + 5;
  } catch {
    return false;
  }
}

export const useAuthStore = defineStore("auth", () => {
  const provider = ref<AuthProviderMode>(
    import.meta.env.VITE_AUTH_PROVIDER === "oidc" ? "oidc" : "local",
  );
  const accessToken = ref<string | null>(null);
  const refreshToken = ref<string | null>(null);
  const principal = ref<AuthPrincipal | null>(null);

  const isAuthenticated = computed(() => Boolean(accessToken.value && principal.value));

  function setSession(token: string, user: AuthPrincipal, refresh: string | null = null) {
    accessToken.value = token;
    refreshToken.value = refresh;
    principal.value = user;
    if (typeof window !== "undefined" && window.localStorage) {
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ token, refresh, user }));
    }
  }

  function clearSession() {
    accessToken.value = null;
    refreshToken.value = null;
    principal.value = null;
    if (typeof window !== "undefined" && window.localStorage) {
      window.localStorage.removeItem(STORAGE_KEY);
    }
  }

  function restoreSession() {
    if (typeof window === "undefined" || !window.localStorage) return;
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return;
    try {
      const parsed = JSON.parse(raw) as {
        token: string;
        refresh?: string | null;
        user: AuthPrincipal;
      };
      if (parsed.token && parsed.user) {
        accessToken.value = parsed.token;
        refreshToken.value = parsed.refresh ?? null;
        principal.value = parsed.user;
      }
    } catch {
      window.localStorage.removeItem(STORAGE_KEY);
    }
  }

  async function loginLocal(email: string, password: string) {
    const res = await apiClient.login(email, password);
    setSession(
      res.access_token,
      {
        userId: res.principal.user_id,
        email: res.principal.email,
        displayName: res.principal.display_name,
        roles: res.principal.roles,
      },
      res.refresh_token,
    );
  }

  async function refreshSession(): Promise<string | null> {
    if (!refreshToken.value || isTokenExpired(refreshToken.value)) {
      return null;
    }
    try {
      const res = await apiClient.refresh(refreshToken.value);
      setSession(
        res.access_token,
        {
          userId: res.principal.user_id,
          email: res.principal.email,
          displayName: res.principal.display_name,
          roles: res.principal.roles,
        },
        res.refresh_token,
      );
      return res.access_token;
    } catch {
      return null;
    }
  }

  function hasRole(role: UserRole): boolean {
    return principal.value?.roles.includes(role) ?? false;
  }

  return {
    provider,
    accessToken,
    refreshToken,
    principal,
    isAuthenticated,
    setSession,
    clearSession,
    restoreSession,
    loginLocal,
    refreshSession,
    hasRole,
  };
});
