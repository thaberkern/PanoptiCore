<script lang="ts">
export interface PickerOption {
  id: string;
  name: string;
  hint: string;
}
</script>

<script setup lang="ts">
import { ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { iconClose } from "@/assets/icons";
import { HIconButton } from "@/components/ui";
import { useAuthStore } from "@/stores/auth";

/** Search field to choose one entry of a server-side list. */
const props = defineProps<{
  label: string;
  name?: string;
  placeholder: string;
  emptyText: string;
  required?: boolean;
  hideLabel?: boolean;
  search: (token: string, query: string) => Promise<PickerOption[]>;
}>();
const model = defineModel<string>({ required: true });
const emit = defineEmits<{ picked: [id: string] }>();

const { t } = useI18n();
const authStore = useAuthStore();
const id = useId();
const query = ref("");
const results = ref<PickerOption[]>([]);
const isOpen = ref(false);
const pickedName = ref(props.name ?? "");
let timer: ReturnType<typeof setTimeout> | undefined;

watch(
  () => props.name,
  (name) => (pickedName.value = name ?? pickedName.value),
);

async function load() {
  if (!authStore.accessToken) return;
  try {
    const text = query.value;
    const found = await props.search(authStore.accessToken, text);
    if (text !== query.value) return;
    results.value = found;
    isOpen.value = true;
  } catch {
    results.value = [];
  }
}
function onInput() {
  clearTimeout(timer);
  timer = setTimeout(load, 200);
}
function pick(option: PickerOption | null) {
  pickedName.value = option?.name ?? "";
  model.value = option?.id ?? "";
  query.value = "";
  isOpen.value = false;
  emit("picked", model.value);
}
function onFocusOut(event: FocusEvent) {
  if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null)) isOpen.value = false;
}
</script>

<template>
  <div class="pc-field search-picker" @focusout="onFocusOut" @keydown.esc="isOpen && ($event.stopPropagation(), (isOpen = false))">
    <label :for="id" :class="{ 'pc-sr-only': hideLabel }">{{ label }}</label>
    <div v-if="model" class="search-picker__value">
      <span>{{ pickedName || model }}</span>
      <HIconButton :icon="iconClose" :label="t('detail.ownerClear')" @click="pick(null)" />
    </div>
    <template v-else>
      <input
        :id="id"
        v-model="query"
        type="search"
        autocomplete="off"
        :placeholder="placeholder"
        :required="required"
        @input="onInput"
        @focus="load"
        @keydown.enter.prevent="results.length === 1 && pick(results[0])"
      />
      <ul v-if="isOpen" class="search-picker__results">
        <li v-for="option in results" :key="option.id">
          <button type="button" @click="pick(option)">
            {{ option.name }} <small class="pc-muted">{{ option.hint }}</small>
          </button>
        </li>
        <li v-if="results.length === 0" class="pc-hint">{{ emptyText }}</li>
      </ul>
    </template>
  </div>
</template>

<style scoped lang="scss">
.search-picker {
  position: relative;

  &__value {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: var(--pc-control-h);
    padding: 0 0.3rem 0 0.7rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--pc-radius);
    background: var(--surface-2);
    font-size: 0.875rem;
  }

  &__results {
    position: absolute;
    top: 100%;
    right: 0;
    left: 0;
    z-index: 20;
    min-width: 14rem;
    max-height: 14rem;
    margin: 0.25rem 0 0;
    padding: 0.3rem;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
    box-shadow: var(--pop-shadow);
    list-style: none;

    button {
      width: 100%;
      padding: 0.4rem 0.5rem;
      border: none;
      border-radius: 7px;
      background: none;
      color: var(--foreground);
      font: inherit;
      font-size: 0.85rem;
      text-align: left;
      cursor: pointer;

      &:hover,
      &:focus-visible {
        background: var(--hover);
      }
    }
  }
}
</style>
