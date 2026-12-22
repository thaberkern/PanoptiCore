<script setup lang="ts">
import { Fragment, isVNode, nextTick, onMounted, useId, useTemplateRef, type VNode, watch } from "vue";
import { centerInRow } from "@/utils/scroll";
import HTab from "./HTab.vue";

/**
 * Tabs following the WAI-ARIA pattern (roving tabindex, arrow keys, Home/End).
 * Expects `HTab` children; only the panel of the active tab is rendered.
 */
const props = defineProps<{ modelValue: string; label: string }>();
const emit = defineEmits<{ "update:modelValue": [value: string] }>();
const slots = defineSlots<{ default(): VNode[] }>();

interface TabEntry {
  value: string;
  label: string;
  vnode: VNode;
}

const baseId = useId();

function collectTabs(nodes: unknown[]): TabEntry[] {
  return nodes.flatMap((node) => {
    if (!isVNode(node)) return [];
    if (node.type === Fragment) return Array.isArray(node.children) ? collectTabs(node.children) : [];
    if (node.type !== HTab) return [];
    return [{ value: String(node.props?.value), label: String(node.props?.label ?? ""), vnode: node }];
  });
}

/** Read during render, so tabs added or removed by `v-if` keep their order. */
function getTabs(): TabEntry[] {
  return collectTabs(slots.default());
}

const list = useTemplateRef("list");

/** On narrow screens the tab list scrolls sideways. */
function revealActiveTab() {
  const tab = list.value?.querySelector<HTMLElement>("[aria-selected=true]");
  if (list.value && tab) centerInRow(list.value, tab);
}
watch(() => props.modelValue, revealActiveTab, { flush: "post" });
onMounted(revealActiveTab);

async function onKeydown(event: KeyboardEvent) {
  const buttons = Array.from((event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>("[role=tab]"));
  const current = buttons.indexOf(event.target as HTMLButtonElement);
  if (current < 0) return;

  const targets: Record<string, number> = {
    ArrowRight: (current + 1) % buttons.length,
    ArrowLeft: (current - 1 + buttons.length) % buttons.length,
    Home: 0,
    End: buttons.length - 1,
  };
  const next = targets[event.key];
  if (next === undefined) return;

  event.preventDefault();
  const button = buttons[next];
  emit("update:modelValue", button.dataset.value ?? "");
  await nextTick();
  button.focus();
}
</script>

<template>
  <div class="h-tabs">
    <div ref="list" class="h-tabs__list" role="tablist" :aria-label="label" @keydown="onKeydown">
      <button
        v-for="tab in getTabs()"
        :id="`${baseId}-tab-${tab.value}`"
        :key="tab.value"
        type="button"
        role="tab"
        class="h-tabs__tab"
        :data-value="tab.value"
        :aria-selected="tab.value === modelValue"
        :aria-controls="tab.value === modelValue ? `${baseId}-panel-${tab.value}` : undefined"
        :tabindex="tab.value === modelValue ? 0 : -1"
        @click="emit('update:modelValue', tab.value)"
      >
        {{ tab.label }}
      </button>
    </div>
    <div
      v-for="tab in getTabs().filter((entry) => entry.value === modelValue)"
      :id="`${baseId}-panel-${tab.value}`"
      :key="tab.value"
      role="tabpanel"
      :aria-labelledby="`${baseId}-tab-${tab.value}`"
    >
      <component :is="tab.vnode" />
    </div>
  </div>
</template>

<style scoped lang="scss">
.h-tabs {
  min-width: 0;

  &__list {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
    margin-bottom: 1.1rem;
    border-bottom: 1px solid var(--border);
  }

  &__tab {
    margin-bottom: -1px;
    padding: 0.6rem 0.85rem;
    border: none;
    border-bottom: 2px solid transparent;
    background: transparent;
    color: var(--muted);
    font: inherit;
    font-size: 0.875rem;
    font-weight: 500;
    line-height: 1.25rem;
    white-space: nowrap;
    cursor: pointer;

    &:hover {
      color: var(--foreground);
    }

    &[aria-selected="true"] {
      border-bottom-color: var(--accent-strong);
      color: var(--foreground);
    }

    &:focus-visible {
      outline: none;
      border-radius: 6px 6px 0 0;
      box-shadow: inset var(--focus-ring);
    }
  }
}

@media (max-width: 640px) {
  .h-tabs__list {
    flex-wrap: nowrap;
    overflow: auto hidden;
  }

  .h-tabs__tab {
    margin-bottom: 0;
  }
}
</style>
