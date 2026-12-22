// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { defineComponent, nextTick, ref } from "vue";
import { iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HInput, HTab, HTable, HTabs, HTag } from "..";

describe("HButton", () => {
  it("does not submit forms by default", () => {
    expect(mount(HButton, { props: { label: "Save" } }).attributes("type")).toBe("button");
    expect(mount(HButton, { props: { label: "Save", type: "submit" } }).attributes("type")).toBe("submit");
  });

  it("is disabled and marked busy while loading, keeping its label", async () => {
    const wrapper = mount(HButton, { props: { label: "Save", loading: true } });
    expect(wrapper.attributes("disabled")).toBeDefined();
    expect(wrapper.attributes("aria-busy")).toBe("true");
    expect(wrapper.text()).toBe("Save");

    await wrapper.setProps({ loading: false });
    expect(wrapper.attributes("disabled")).toBeUndefined();
    expect(wrapper.attributes("aria-busy")).toBeUndefined();
  });
});

describe("HIconButton", () => {
  it("exposes its label as accessible name and hides the icon", () => {
    const wrapper = mount(HIconButton, { props: { icon: iconTrash, label: "Delete" } });
    expect(wrapper.attributes("aria-label")).toBe("Delete");
    expect(wrapper.attributes("type")).toBe("button");
    expect(wrapper.get("svg").attributes("aria-hidden")).toBe("true");
  });
});

describe("HTag", () => {
  it("defaults to the neutral color", () => {
    expect(mount(HTag, { props: { label: "x" } }).classes()).toContain("h-tag--neutral");
  });
});

describe("HInput", () => {
  it("links label, input and error message", () => {
    const wrapper = mount(HInput, { props: { label: "Name", error: "Required", hint: "Hint" } });
    const input = wrapper.get("input");
    expect(input.attributes("id")).toBeTruthy();
    expect(wrapper.get("label").attributes("for")).toBe(input.attributes("id"));
    expect(input.attributes("aria-invalid")).toBe("true");
    expect(wrapper.get(`#${input.attributes("aria-describedby")}`).text()).toBe("Required");
  });

  it("emits strings for number inputs", async () => {
    const wrapper = mount(HInput, { props: { label: "Days", type: "number", modelValue: 180 } });
    await wrapper.get("input").setValue("90");
    expect(wrapper.emitted("update:modelValue")).toEqual([["90"]]);
  });

  it("passes the class to the field and other attributes to the input", () => {
    const wrapper = mount(HInput, { props: { label: "Name" }, attrs: { class: "wide", placeholder: "Type…" } });
    expect(wrapper.classes()).toContain("wide");
    expect(wrapper.get("input").attributes("placeholder")).toBe("Type…");
    expect(wrapper.get("input").classes()).not.toContain("wide");
  });
});

describe("HTable", () => {
  it("shows the empty slot only when marked as empty", async () => {
    const wrapper = mount(HTable, { slots: { default: "<tr><td>Row</td></tr>", empty: "Nothing" } });
    expect(wrapper.text()).not.toContain("Nothing");
    await wrapper.setProps({ isEmpty: true });
    expect(wrapper.text()).toContain("Nothing");
  });
});

describe("HTabs", () => {
  const Host = defineComponent({
    components: { HTabs, HTab },
    setup: () => ({ active: ref("a"), count: ref(1), showB: ref(false) }),
    template: `
      <HTabs v-model="active" label="Sections">
        <HTab value="a" label="A">Panel A {{ count }}</HTab>
        <HTab v-if="showB" value="b" label="B">Panel B</HTab>
        <HTab value="c" :label="'C ' + count">Panel C</HTab>
      </HTabs>`,
  });
  const mountHost = () => mount(Host, { attachTo: document.body });

  it("renders only the active panel and links it to its tab", () => {
    const wrapper = mountHost();
    const panel = wrapper.get("[role=tabpanel]");
    const selected = wrapper.get("[aria-selected=true]");
    expect(panel.text()).toBe("Panel A 1");
    expect(selected.attributes("aria-controls")).toBe(panel.attributes("id"));
    expect(panel.attributes("aria-labelledby")).toBe(selected.attributes("id"));
    wrapper.unmount();
  });

  it("supports arrow keys, Home and End with roving tabindex", async () => {
    const wrapper = mountHost();
    const press = async (key: string) => {
      document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
      await nextTick();
      await nextTick();
      return document.activeElement?.textContent?.trim();
    };
    (wrapper.get("[role=tab]").element as HTMLElement).focus();

    expect(await press("ArrowRight")).toBe("C 1");
    expect(wrapper.get("[role=tabpanel]").text()).toBe("Panel C");
    expect(wrapper.findAll("[role=tab]").map((tab) => tab.attributes("tabindex"))).toEqual(["-1", "0"]);
    expect(await press("ArrowRight")).toBe("A");
    expect(await press("End")).toBe("C 1");
    expect(await press("Home")).toBe("A");
    wrapper.unmount();
  });

  it("keeps the tab order and updates content when tabs change", async () => {
    const wrapper = mountHost();
    Object.assign(wrapper.vm, { showB: true, count: 2 });
    await nextTick();
    expect(wrapper.findAll("[role=tab]").map((tab) => tab.text())).toEqual(["A", "B", "C 2"]);
    expect(wrapper.get("[role=tabpanel]").text()).toBe("Panel A 2");
    wrapper.unmount();
  });
});
