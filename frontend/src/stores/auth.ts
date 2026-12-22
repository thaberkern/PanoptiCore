import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { apiClient, type LoginResponseDTO, type UserRoleKey } from "@/api/client";

export type AuthProviderMode = "local" | "oidc";
export type UserRole = UserRoleKey;
/** Ordered by rank, each role includes the ones before. */
export const USER_ROLES: UserRole[] = ["Viewer", "Contributor", "Architect", "Admin"];

export interface AuthPrincipal {
  userId: string;
  email: string;
  displayName: string;
  roles: UserRole[];
  /** Signed in with a one-time password. */
  mustChangePassword?: boolean;
}

function toPrincipal(source: LoginResponseDTO["principal"]): AuthPrincipal {
  return {
    userId: source.user_id,
    email: source.email,
    displayName: source.display_name,
    roles: source.roles,
    mustChangePassword: source.must_change_password ?? false,
  };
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

  function applyLogin(res: LoginResponseDTO) {
    setSession(res.access_token, toPrincipal(res.principal), res.refresh_token);
  }

  async function loginLocal(email: string, password: string) {
    applyLogin(await apiClient.login(email, password));
  }

  async function changePassword(current: string, next: string) {
    if (!accessToken.value) return;
    applyLogin(await apiClient.changePassword(accessToken.value, current, next));
  }

  /** Picks up a role or name that an admin changed since the last login. */
  async function syncPrincipal() {
    if (!accessToken.value) return;
    try {
      const { principal: current } = await apiClient.getMe(accessToken.value);
      if (accessToken.value) setSession(accessToken.value, toPrincipal(current), refreshToken.value);
    } catch {
      // An ended session is handled by the 401 interceptor.
    }
  }

  async function refreshSession(): Promise<string | null> {
    if (!refreshToken.value || isTokenExpired(refreshToken.value)) {
      return null;
    }
    try {
      const res = await apiClient.refresh(refreshToken.value);
      applyLogin(res);
      return res.access_token;
    } catch {
      return null;
    }
  }

  const rank = computed(() => Math.max(-1, ...(principal.value?.roles ?? []).map((r) => USER_ROLES.indexOf(r))));
  const role = computed<UserRole | "">(() => USER_ROLES[rank.value] ?? "");
  const atLeast = (needed: UserRole) => computed(() => rank.value >= USER_ROLES.indexOf(needed));
  const canEdit = atLeast("Contributor");
  const canDelete = atLeast("Architect");
  const canManageKpis = atLeast("Architect");
  const isAdmin = atLeast("Admin");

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
    changePassword,
    syncPrincipal,
    role,
    canEdit,
    canDelete,
    canManageKpis,
    isAdmin,
  };
});
