// @vitest-environment happy-dom
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia } from "pinia";
import { describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";
import type { AdvancedFilterDTO, MetaType } from "@/api/client";
import AdvancedFilterBar from "@/components/AdvancedFilterBar.vue";
import { i18n } from "@/i18n";

async function mountBar(modelValue: AdvancedFilterDTO) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/", component: { template: "<div />" } }],
  });
  await router.push("/");
  return mount(AdvancedFilterBar, {
    props: {
      scope: "inventory",
      metaTypes: [{ key: "Application", label: "Application" }] as MetaType[],
      elementTypes: [],
      attributeDefs: [],
      modelValue,
    },
    global: { plugins: [router, i18n, createPinia()] },
  });
}

describe("AdvancedFilterBar", () => {
  it("activates a new condition only when the filter is applied", async () => {
    const bar = await mountBar({ combinator: "AND", rules: [] });
    await bar.find(".adv-filter__toggle").trigger("click");

    expect(bar.findAll(".adv-filter__rule")).toHaveLength(1);
    expect(bar.find(".adv-filter__count").exists()).toBe(false);
    expect(bar.emitted("update:modelValue")).toBeUndefined();

    await bar.findAll(".adv-filter__footer button").at(-1)!.trigger("click");
    await flushPromises();
    expect(bar.emitted("update:modelValue")).toEqual([
      [{ combinator: "AND", rules: [{ field: "type", operator: "eq", value: "Application" }] }],
    ]);
    expect(bar.emitted("apply")).toHaveLength(1);
  });

  it("removes an active condition via its chip", async () => {
    i18n.global.locale.value = "de-DE";
    const bar = await mountBar({
      combinator: "AND",
      rules: [{ field: "lifecycle_phase", operator: "eq", value: "Active" }],
    });
    expect(bar.find(".adv-filter__chip").text()).toContain("Lebenszyklus = Aktiv");
    await bar.find(".adv-filter__chip-x").trigger("click");
    expect(bar.emitted("update:modelValue")).toEqual([[{ combinator: "AND", rules: [] }]]);
  });
});
