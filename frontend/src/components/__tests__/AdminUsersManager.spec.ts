// @vitest-environment happy-dom
import { flushPromises, mount, RouterLinkStub } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, apiClient, type ManagedUserDTO } from "@/api/client";
import AdminUsersManager from "@/components/AdminUsersManager.vue";
import { i18n } from "@/i18n";
import { useAuthStore } from "@/stores/auth";

const base = { status: "active", owned_components: 0 } as const;
const users: ManagedUserDTO[] = [
  { ...base, id: "me", email: "me@example.org", display_name: "Me", role: "Admin" },
  { ...base, id: "u2", email: "ann@example.org", display_name: "Ann", role: "Viewer", owned_components: 2 },
];

async function mountManager() {
  const wrapper = mount(AdminUsersManager, { global: { plugins: [i18n], stubs: { RouterLink: RouterLinkStub } } });
  await flushPromises();
  return wrapper;
}

describe("AdminUsersManager", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    setActivePinia(createPinia());
    i18n.global.locale.value = "en-US";
    useAuthStore().setSession("token", { userId: "me", email: "me@example.org", displayName: "Me", roles: ["Admin"] });
    vi.spyOn(apiClient, "listManagedUsers").mockResolvedValue({ items: users, total: 2 });
  });

  it("offers no reset or deactivation for the own account", async () => {
    const rows = (await mountManager()).findAll("tbody tr");
    expect(rows[0].findAll("button")).toHaveLength(1);
    expect(rows[1].findAll("button")).toHaveLength(3);
  });

  it("shows the one-time password once after creating a user", async () => {
    vi.spyOn(apiClient, "createUser").mockResolvedValue({
      user_id: "u3",
      one_time_password: "abcde-fghjk",
      expires_at: "2026-12-30T00:00:00Z",
    });
    const wrapper = await mountManager();
    await wrapper.get(".users__new").trigger("click");
    const [name, email] = wrapper.findAll(".pc-modal input");
    await name.setValue("Bob");
    await email.setValue("bob@example.org");
    await wrapper.get(".pc-modal").trigger("submit");
    await flushPromises();
    expect(apiClient.createUser).toHaveBeenCalledWith("token", { email: "bob@example.org", display_name: "Bob", role: "Viewer" });
    expect(wrapper.get("code").text()).toBe("abcde-fghjk");
    await wrapper.get(".pc-form-actions button").trigger("click");
    expect(wrapper.text()).not.toContain("abcde-fghjk");
  });

  it("keeps the dialog open and explains a taken email", async () => {
    vi.spyOn(apiClient, "createUser").mockRejectedValue(new ApiError(409, "x", "EMAIL_TAKEN"));
    const wrapper = await mountManager();
    await wrapper.get(".users__new").trigger("click");
    await wrapper.get(".pc-modal").trigger("submit");
    await flushPromises();
    expect(wrapper.get("[role=alert]").text()).toBe("There is already a user with this email.");
  });
});
