import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
import { isTokenExpired, useAuthStore } from "../auth";

function makeJwt(expSeconds: number): string {
  const header = btoa(JSON.stringify({ alg: "HS256", typ: "JWT" }));
  const payload = btoa(JSON.stringify({ sub: "u-1", exp: expSeconds }));
  return `${header}.${payload}.sig`;
}

describe("isTokenExpired", () => {
  it("detects expired and valid JWT tokens", () => {
    const now = 1_800_000_000;
    expect(isTokenExpired(makeJwt(now - 60), now)).toBe(true);
    expect(isTokenExpired(makeJwt(now + 3600), now)).toBe(false);
    expect(isTokenExpired(null, now)).toBe(true);
  });
});

describe("useAuthStore", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it("defaults to local auth provider and unauthenticated state", () => {
    const store = useAuthStore();
    expect(store.provider).toBe("local");
    expect(store.isAuthenticated).toBe(false);
    expect(store.role).toBe("");
    expect(store.canEdit).toBe(false);
  });

  it("sets and clears session with role checks", () => {
    const store = useAuthStore();
    store.setSession("jwt-token", {
      userId: "u-1",
      email: "architect@example.com",
      displayName: "Lead Architect",
      roles: ["Architect"],
    });

    expect(store.isAuthenticated).toBe(true);
    expect(store.role).toBe("Architect");
    expect(store.canEdit).toBe(true);
    expect(store.canManageKpis).toBe(true);
    expect(store.isAdmin).toBe(false);

    store.clearSession();
    expect(store.isAuthenticated).toBe(false);
  });

  it("uses the highest of several roles", () => {
    const store = useAuthStore();
    store.setSession("jwt", { userId: "u", email: "a@example.org", displayName: "A", roles: ["Viewer", "Admin", "Contributor"] });
    expect(store.role).toBe("Admin");
    expect(store.isAdmin).toBe(true);
  });
});
