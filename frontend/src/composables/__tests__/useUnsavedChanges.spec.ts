// @vitest-environment happy-dom
import { flushPromises, mount } from "@vue/test-utils";
import { expect, it } from "vitest";
import { defineComponent, ref } from "vue";
import { createMemoryHistory, createRouter, RouterView } from "vue-router";
import { confirmState, settleConfirm } from "@/composables/useConfirm";
import { useUnsavedChanges } from "@/composables/useUnsavedChanges";

it("asks before leaving with unsaved changes, but not when only the tab changes", async () => {
  const dirty = ref(true);
  const page = defineComponent({
    setup() {
      useUnsavedChanges(dirty);
      return () => null;
    },
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/item/:id", component: page },
      { path: "/other", component: { render: () => null } },
    ],
  });
  await router.push("/item/1");
  mount(RouterView, { global: { plugins: [router] } });
  await flushPromises();

  await router.push("/item/1?tab=relations");
  expect(confirmState.open).toBe(false);

  for (const [answer, path] of [[false, "/item/1"], [true, "/other"]] as const) {
    const navigation = router.push("/other");
    await flushPromises();
    expect(confirmState.open).toBe(true);
    settleConfirm(answer);
    await navigation;
    expect(router.currentRoute.value.path).toBe(path);
  }
});
