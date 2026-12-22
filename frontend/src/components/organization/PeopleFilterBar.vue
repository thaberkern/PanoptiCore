<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import type { PeopleFilter } from "@/api/organization";
import { countryName } from "@/organization/countries";
import type { OrgLists } from "@/organization/useOrgLists";
import MultiSelect from "./MultiSelect.vue";

const props = defineProps<{ modelValue: PeopleFilter; lists: OrgLists }>();
const emit = defineEmits<{ "update:modelValue": [value: PeopleFilter] }>();

const { t, locale } = useI18n();

const options = computed(() => {
  const codes = [...new Set(props.lists.locations.map((l) => l.country_code))];
  return {
    tag: props.lists.tags.map((x) => ({ value: x.id, label: x.name })),
    location: props.lists.locations.map((x) => ({ value: x.id, label: x.name })),
    country: codes
      .map((code) => ({ value: code, label: countryName(code, locale.value) }))
      .sort((a, b) => a.label.localeCompare(b.label, locale.value)),
  };
});
const isActive = computed(() => {
  const f = props.modelValue;
  return Boolean(f.q.trim()) || f.tag.length + f.location.length + f.country.length > 0;
});

function set(change: Partial<PeopleFilter>) {
  emit("update:modelValue", { ...props.modelValue, ...change });
}
</script>

<template>
  <div class="pc-search">
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
      <circle cx="11" cy="11" r="8" />
      <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
    </svg>
    <input
      :value="modelValue.q"
      type="search"
      :placeholder="t('org.searchPeople')"
      :aria-label="t('org.searchPeople')"
      @input="set({ q: ($event.target as HTMLInputElement).value })"
    />
  </div>
  <MultiSelect
    v-for="key in ['tag', 'location', 'country'] as const"
    :key="key"
    class="people-filter__select"
    :model-value="modelValue[key]"
    :options="options[key]"
    :label="t(`org.filter.${key}`)"
    :placeholder="t(`org.filter.${key}All`)"
    @update:model-value="set({ [key]: $event })"
  />
  <button v-if="isActive" type="button" class="people-filter__reset" @click="set({ q: '', tag: [], location: [], country: [] })">
    {{ t("org.filter.reset") }}
  </button>
</template>

<style scoped lang="scss">
.people-filter {
  &__select {
    flex: 0 1 170px;

    @media (max-width: 640px) {
      flex: 1 1 45%;
    }
  }

  &__reset {
    padding: 0.3rem;
    border: none;
    background: none;
    color: var(--accent-text);
    font: inherit;
    font-size: 0.82rem;
    font-weight: 500;
    cursor: pointer;

    &:hover {
      text-decoration: underline;
    }

    &:focus-visible {
      outline: none;
      border-radius: 6px;
      box-shadow: var(--focus-ring);
    }
  }
}
</style>
