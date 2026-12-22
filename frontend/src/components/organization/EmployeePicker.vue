<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { type EmployeeDTO, orgApi, type RefDTO } from "@/api/organization";
import { useAuthStore } from "@/stores/auth";

/** Search for one employee. With `modelValue` the choice is shown and can be cleared. */
const props = defineProps<{ modelValue?: RefDTO | null; label: string; excludeIds?: string[]; disabled?: boolean }>();
const emit = defineEmits<{ "update:modelValue": [value: EmployeeDTO | null] }>();

const { t } = useI18n();
const authStore = useAuthStore();
const query = ref("");
const results = ref<EmployeeDTO[]>([]);
const searched = ref(false);

let requestId = 0;
let debounce: ReturnType<typeof setTimeout> | undefined;
watch(query, (q) => {
  clearTimeout(debounce);
  const id = ++requestId;
  searched.value = false;
  if (!q.trim()) {
    results.value = [];
    return;
  }
  debounce = setTimeout(async () => {
    if (!authStore.accessToken) return;
    try {
      const page = await orgApi.listEmployees(authStore.accessToken, { q, tag: [], location: [], country: [] }, 20, 0);
      if (id !== requestId) return;
      results.value = page.items.filter((e) => !props.excludeIds?.includes(e.id)).slice(0, 8);
    } catch {
      if (id === requestId) results.value = [];
    }
    if (id === requestId) searched.value = true;
  }, 200);
});
onBeforeUnmount(() => clearTimeout(debounce));

function pick(employee: EmployeeDTO) {
  query.value = "";
  emit("update:modelValue", employee);
}

function onEscape(event: KeyboardEvent) {
  if (!query.value) return;
  event.stopPropagation();
  query.value = "";
}
</script>

<template>
  <div class="employee-picker">
    <div v-if="modelValue" class="employee-picker__chosen">
      <span>{{ modelValue.name }}</span>
      <button
        v-if="!disabled"
        type="button"
        class="pc-icon-btn pc-icon-btn--ghost"
        :title="t('org.clearPerson', { name: modelValue.name })"
        :aria-label="t('org.clearPerson', { name: modelValue.name })"
        @click="emit('update:modelValue', null)"
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
      </button>
    </div>
    <template v-else>
      <input
        v-model="query"
        type="search"
        class="pc-input"
        :placeholder="t('org.searchPerson')"
        :aria-label="label"
        :disabled="disabled"
        autocomplete="off"
        @keydown.esc="onEscape"
        @keydown.enter.prevent="results[0] && pick(results[0])"
      />
      <ul v-if="query.trim() && results.length > 0" class="employee-picker__results">
        <li v-for="e in results" :key="e.id">
          <button type="button" @click="pick(e)">
            <strong>{{ e.name }}</strong>
            <small>{{ e.email }}</small>
          </button>
        </li>
      </ul>
      <p v-else-if="query.trim() && searched" class="employee-picker__results employee-picker__none">{{ t("org.noPeople") }}</p>
    </template>
  </div>
</template>

<style scoped lang="scss">
.employee-picker {
  position: relative;

  &__chosen {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    min-height: var(--pc-control-h);
    padding: 0 0.25rem 0 0.7rem;
    border: 1px solid var(--border);
    border-radius: var(--pc-radius);
    background: var(--surface-2);
    font-size: 0.875rem;
  }

  &__results {
    position: absolute;
    z-index: 30;
    top: calc(100% + 4px);
    left: 0;
    right: 0;
    margin: 0;
    padding: 0.3rem;
    list-style: none;
    border: 1px solid var(--border);
    border-radius: var(--pc-radius);
    background: var(--surface);
    box-shadow: var(--pop-shadow);

    button {
      display: flex;
      flex-direction: column;
      width: 100%;
      padding: 0.4rem 0.5rem;
      border: none;
      border-radius: 6px;
      background: transparent;
      color: inherit;
      font: inherit;
      font-size: 0.875rem;
      text-align: left;
      cursor: pointer;

      &:hover,
      &:focus-visible {
        outline: none;
        background: var(--surface-2);
      }
    }

    small {
      color: var(--muted);
    }
  }

  &__none {
    padding: 0.6rem;
    color: var(--muted);
    font-size: 0.85rem;
  }
}
</style>
