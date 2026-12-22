// @vitest-environment happy-dom
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
import { router } from "@/router";
import { type UserRole, useAuthStore } from "@/stores/auth";

function signIn(role: UserRole, mustChangePassword = false) {
  useAuthStore().setSession("token", { userId: "u", email: "a@example.org", displayName: "A", roles: [role], mustChangePassword });
}

describe("route guard", () => {
  beforeEach(async () => {
    localStorage.clear();
    setActivePinia(createPinia());
    await router.replace("/login");
  });

  it.each([
    ["Viewer", "dashboard"],
    ["Contributor", "dashboard"],
    ["Architect", "admin"],
    ["Admin", "admin"],
  ] as const)("sends %s from /admin to %s", async (role, target) => {
    signIn(role);
    await router.push("/admin");
    expect(router.currentRoute.value.name).toBe(target);
  });

  it("keeps users with a one-time password on the password page", async () => {
    signIn("Admin", true);
    await router.push("/adrs");
    expect(router.currentRoute.value.name).toBe("password");
    expect(router.currentRoute.value.query.redirect).toBe("/adrs");
  });
});
