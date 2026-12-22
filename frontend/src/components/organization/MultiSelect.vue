<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

/** Drop-down with checkboxes. Shows the selected names, or `placeholder` if nothing is selected. */
const props = defineProps<{
  modelValue: string[];
  options: { value: string; label: string }[];
  label: string;
  placeholder: string;
}>();
const emit = defineEmits<{ "update:modelValue": [value: string[]] }>();

const SEARCH_FROM = 10;

const { t } = useI18n();
const root = useTemplateRef("root");
const trigger = useTemplateRef("trigger");
const isOpen = ref(false);
const query = ref("");

const summary = computed(() => {
  const names = props.options.filter((o) => props.modelValue.includes(o.value)).map((o) => o.label);
  return names.length > 0 ? names.join(", ") : props.placeholder;
});
const visibleOptions = computed(() => {
  const q = query.value.trim().toLowerCase();
  return q ? props.options.filter((o) => o.label.toLowerCase().includes(q)) : props.options;
});

function toggleOpen() {
  isOpen.value = !isOpen.value;
  query.value = "";
}

function toggle(value: string) {
  const selected = props.modelValue.includes(value)
    ? props.modelValue.filter((v) => v !== value)
    : [...props.modelValue, value];
  emit("update:modelValue", selected);
}

/** Only closes the list, not a dialog around it. */
function onEscape(event: KeyboardEvent) {
  if (!isOpen.value) return;
  event.stopPropagation();
  isOpen.value = false;
  trigger.value?.focus();
}

function onOutside(event: Event) {
  if (isOpen.value && !root.value?.contains(event.target as globalThis.Node)) isOpen.value = false;
}
onMounted(() => {
  document.addEventListener("pointerdown", onOutside);
  document.addEventListener("focusin", onOutside);
});
onBeforeUnmount(() => {
  document.removeEventListener("pointerdown", onOutside);
  document.removeEventListener("focusin", onOutside);
});
</script>

<template>
  <div ref="root" class="multi-select" @keydown.esc="onEscape">
    <button
      ref="trigger"
      type="button"
      class="multi-select__trigger"
      :class="{ 'has-value': modelValue.length > 0 }"
      :aria-expanded="isOpen"
      :aria-label="`${label}: ${summary}`"
      :title="summary"
      @click="toggleOpen"
    >
      <span class="multi-select__summary">{{ summary }}</span>
      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" aria-hidden="true">
        <path d="m6 9 6 6 6-6" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
    </button>
    <div v-if="isOpen" class="multi-select__list" role="group" :aria-label="label">
      <input
        v-if="options.length >= SEARCH_FROM"
        v-model="query"
        type="search"
        class="pc-input pc-input--sm"
        :placeholder="t('nav.search')"
        :aria-label="`${label}: ${t('nav.search')}`"
      />
      <label v-for="o in visibleOptions" :key="o.value" class="pc-check multi-select__option">
        <input type="checkbox" :checked="modelValue.includes(o.value)" @change="toggle(o.value)" />
        <span>{{ o.label }}</span>
      </label>
      <p v-if="visibleOptions.length === 0" class="pc-hint">{{ t("org.noOptions") }}</p>
    </div>
  </div>
</template>

<style scoped lang="scss">
.multi-select {
  position: relative;
  min-width: 0;

  &__trigger {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    width: 100%;
    min-height: var(--pc-control-h);
    padding: 0.25rem 0.7rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--pc-radius);
    background: var(--surface);
    color: var(--foreground);
    font: inherit;
    font-size: 0.875rem;
    cursor: pointer;

    &.has-value {
      border-color: var(--accent-strong);
    }

    &:focus-visible {
      outline: none;
      box-shadow: var(--focus-ring);
    }

    svg {
      flex-shrink: 0;
    }
  }

  &__summary {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  &__list {
    position: absolute;
    z-index: 30;
    top: calc(100% + 4px);
    left: 0;
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    min-width: 100%;
    width: max-content;
    max-width: min(320px, 80vw);
    max-height: 280px;
    overflow-y: auto;
    padding: 0.4rem;
    border: 1px solid var(--border);
    border-radius: var(--pc-radius);
    background: var(--surface);
    box-shadow: var(--pop-shadow);
  }

  &__option {
    padding: 0.35rem 0.4rem;
    border-radius: 6px;
    font-size: 0.875rem;

    &:hover {
      background: var(--surface-2);
    }
  }
}
</style>
