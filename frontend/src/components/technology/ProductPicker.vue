<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { technologyApi, type TechProductDTO, type TechProductDetailDTO } from "@/api/technology";
import { HButton, HInput } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";

/** Dialog to choose a technology from the catalog. */
const props = defineProps<{ query?: string }>();
const emit = defineEmits<{ close: []; select: [product: TechProductDTO] }>();

const { t } = useI18n();
const { error, run } = useAction();
const query = ref(props.query ?? "");
const products = ref<TechProductDetailDTO[]>([]);
const loaded = ref(false);
let timer: ReturnType<typeof setTimeout> | undefined;

function search() {
  return run(async (token) => {
    const q = query.value;
    products.value = (await technologyApi.catalog(token, { q, limit: 30 })).items;
    loaded.value = true;
    if (q !== query.value) schedule();
  });
}
function schedule() {
  clearTimeout(timer);
  timer = setTimeout(search, 200);
}
onMounted(search);
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('close')">
    <div v-modal-escape="() => emit('close')" class="pc-modal" role="dialog" aria-modal="true" aria-labelledby="picker-title">
      <div class="pc-modal__head">
        <h2 id="picker-title" class="pc-modal__title">{{ t("tech.pickProduct") }}</h2>
      </div>
      <HInput v-model="query" type="search" :label="t('tech.pickSearch')" @update:model-value="schedule" />
      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
      <ul class="picker">
        <li v-for="p in products" :key="p.id">
          <button type="button" class="picker__option" @click="emit('select', p)">
            <span>{{ p.name }}</span>
            <small class="pc-muted">{{ p.source === "custom" ? t("tech.own") : p.category }}</small>
          </button>
        </li>
      </ul>
      <p v-if="loaded && products.length === 0" class="pc-hint">{{ t("tech.pickNone") }}</p>
      <div class="pc-form-actions">
        <slot />
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('close')" />
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.picker {
  min-height: 12rem;
  margin: 0;
  padding: 0;
  list-style: none;

  &__option {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    width: 100%;
    padding: 0.5rem 0.6rem;
    border: none;
    border-radius: var(--pc-radius);
    background: none;
    color: var(--foreground);
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:hover {
      background: var(--hover);
    }

    &:focus-visible {
      outline: none;
      box-shadow: inset var(--focus-ring);
    }
  }
}
</style>
