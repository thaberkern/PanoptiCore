<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { technologyApi, type ProductUseDTO, type TechProductDTO } from "@/api/technology";
import LevelTag from "@/components/technology/LevelTag.vue";
import OwnTechnologyDialog from "@/components/technology/OwnTechnologyDialog.vue";
import { HButton, HTable, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { useAuthStore } from "@/stores/auth";
import { supportText, TECH_LEVELS } from "@/utils/technology";

const { t } = useI18n();
const authStore = useAuthStore();
const { busy, error, status, run } = useAction();

const query = ref("");
const level = ref("");
const items = ref<ProductUseDTO[]>([]);
const total = ref(0);
const open = ref<ProductUseDTO | null>(null);
const editing = ref<{ product: TechProductDTO | null } | null>(null);
let timer: ReturnType<typeof setTimeout> | undefined;

function load(more = false) {
  return run(async (token) => {
    const page = await technologyApi.list(token, { q: query.value, level: level.value, limit: 50, offset: more ? items.value.length : 0 });
    items.value = more ? [...items.value, ...page.items] : page.items;
    total.value = page.total;
  }, status.value);
}
watch(level, () => load());
watch(query, () => {
  clearTimeout(timer);
  timer = setTimeout(load, 250);
});
onMounted(() => load());

async function toggle(item: ProductUseDTO) {
  if (open.value?.product.id === item.product.id) {
    open.value = null;
    return;
  }
  await run(async (token) => (open.value = await technologyApi.usage(token, item.product.id)));
}

async function finish(message: string) {
  editing.value = null;
  open.value = null;
  await load();
  status.value = message;
}
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <input v-model="query" type="search" class="pc-input" :placeholder="t('tech.search')" :aria-label="t('tech.search')" />
      <select v-model="level" :aria-label="t('tech.risk')">
        <option value="">{{ t("tech.allLevels") }}</option>
        <option v-for="l in TECH_LEVELS" :key="l" :value="l">{{ t(`tech.level.${l}`) }}</option>
      </select>
      <span class="pc-toolbar__spacer" />
      <HButton v-if="authStore.canDelete" :label="t('tech.newOwn')" @click="editing = { product: null }" />
    </div>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <HTable :is-empty="items.length === 0 && !busy">
      <template #head>
        <tr>
          <th>{{ t("tech.product") }}</th>
          <th>{{ t("tech.versions") }}</th>
          <th>{{ t("tech.supportEnd") }}</th>
          <th>{{ t("tech.risk") }}</th>
          <th>{{ t("tech.assets") }}</th>
        </tr>
      </template>
      <template v-for="item in items" :key="item.product.id">
        <tr v-for="(cycle, index) in item.cycles" :key="cycle.cycle">
          <td v-if="index === 0" :rowspan="item.cycles.length" class="tech-list__product">
            <button
              type="button"
              class="tech-list__name pc-name-link"
              :aria-expanded="open?.product.id === item.product.id"
              @click="toggle(item)"
            >
              {{ item.product.name }}
            </button>
            <HTag v-if="item.product.source === 'custom'" :label="t('tech.own')" />
          </td>
          <td class="pc-mono" :title="cycle.versions.join(', ')">{{ cycle.cycle || cycle.versions.join(", ") }}</td>
          <td>{{ cycle.cycle ? supportText(cycle.dates?.security_support) : t("tech.cycleNone") }}</td>
          <td><LevelTag :level="cycle.level" /></td>
          <td>{{ cycle.asset_count }}</td>
        </tr>
        <tr v-if="open?.product.id === item.product.id">
          <td colspan="5" class="tech-list__detail">
            <div class="tech-list__head">
              <h3 class="pc-section__title">{{ t("tech.usedBy") }}</h3>
              <a v-if="open.product.link" :href="open.product.link" target="_blank" rel="noopener noreferrer">endoflife.date</a>
              <HButton
                v-if="authStore.canDelete"
                :label="t('tech.editOwn')"
                variant="secondary"
                size="sm"
                @click="editing = { product: open.product }"
              />
            </div>
            <ul class="tech-list__assets">
              <template v-for="cycle in open.cycles" :key="cycle.cycle">
                <li v-for="asset in cycle.assets" :key="`${asset.id}-${asset.version}`">
                  <RouterLink :to="`/inventory/${asset.id}?tab=bom`" class="pc-name-link">{{ asset.name }}</RouterLink>
                  <span class="pc-mono">{{ asset.version }}</span>
                  <span v-if="asset.path.length > 1" class="pc-muted">{{ t("tech.via", { path: asset.path.slice(1).join(" → ") }) }}</span>
                  <LevelTag :level="cycle.level" />
                </li>
              </template>
            </ul>
          </td>
        </tr>
      </template>
      <template #empty>
        <p class="pc-empty pc-empty__text">{{ t("tech.noTechnologies") }}</p>
      </template>
    </HTable>
    <div v-if="items.length < total">
      <HButton
        :label="t('inventory.loadMoreChildren', { loaded: items.length, total })"
        variant="secondary"
        size="sm"
        :loading="busy"
        @click="load(true)"
      />
    </div>
    <OwnTechnologyDialog
      v-if="editing"
      :product="editing.product"
      @close="editing = null"
      @saved="finish(t('tech.saved', { name: $event }))"
      @deleted="finish(t('tech.deleted', { name: $event }))"
    />
  </div>
</template>

<style scoped lang="scss">
.tech-list {
  &__product {
    vertical-align: top;
  }

  &__name {
    display: block;
    padding: 0;
    border: none;
    background: none;
    font: inherit;
    font-weight: 500;
    text-align: left;
    cursor: pointer;
  }

  &__detail {
    background: var(--surface-2);
  }

  &__head {
    display: flex;
    align-items: center;
    gap: 1rem;
    margin-bottom: 0.5rem;
  }

  &__assets {
    display: grid;
    gap: 0.4rem;
    margin: 0;
    padding: 0;
    list-style: none;

    li {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.25rem 0.75rem;
    }
  }
}
</style>
