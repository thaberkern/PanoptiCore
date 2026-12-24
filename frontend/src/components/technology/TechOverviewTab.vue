<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { technologyApi, type TechOverviewDTO } from "@/api/technology";
import LevelBar from "@/components/technology/LevelBar.vue";
import { useAction } from "@/composables/useAction";

const { t } = useI18n();
const { error, run } = useAction();
const overview = ref<TechOverviewDTO | null>(null);

const peak = computed(() => Math.max(1, ...(overview.value?.quarters.map((q) => q.applications) ?? [])));
const hasEnds = computed(() => overview.value?.quarters.some((q) => q.applications > 0));
const isEmpty = computed(() => {
  const levels = overview.value?.levels;
  return levels !== undefined && levels.high + levels.medium + levels.low === 0;
});
const groups = computed(() => [
  { key: "domains", items: overview.value?.domains ?? [] },
  { key: "capabilities", items: overview.value?.capabilities ?? [] },
]);

onMounted(() => run(async (token) => (overview.value = await technologyApi.overview(token))));
</script>

<template>
  <div class="pc-page">
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <template v-if="overview">
      <div v-if="isEmpty" class="pc-empty">
        <p class="pc-empty__title">{{ t("tech.emptyTitle") }}</p>
        <p class="pc-empty__text">{{ t("tech.emptyText") }}</p>
      </div>
      <section class="pc-section">
        <h2 class="pc-section__title">{{ t("tech.applications") }}</h2>
        <LevelBar :levels="overview.levels" />
      </section>
      <section class="pc-section">
        <h2 class="pc-section__title">{{ t("tech.quarters") }}</h2>
        <ol v-if="hasEnds" class="quarters">
          <li v-for="q in overview.quarters" :key="q.quarter" class="quarters__item">
            <span class="pc-sr-only">{{ t("tech.quarterLabel", { quarter: q.quarter, count: q.applications }, q.applications) }}</span>
            <span class="quarters__value" aria-hidden="true">{{ q.applications || "" }}</span>
            <span class="quarters__bar" aria-hidden="true" :style="{ height: `${(q.applications / peak) * 6}rem` }" />
            <span class="quarters__label" aria-hidden="true">{{ q.quarter.slice(5) }}<br />{{ q.quarter.slice(0, 4) }}</span>
          </li>
        </ol>
        <p v-else class="pc-hint">{{ t("tech.quartersNone") }}</p>
      </section>
      <div class="overview-groups">
        <section v-for="group in groups" :key="group.key" class="pc-section">
          <h2 class="pc-section__title">{{ t(`tech.${group.key}`) }}</h2>
          <p v-if="group.items.length === 0" class="pc-hint">{{ t("tech.groupsNone") }}</p>
          <div v-for="item in group.items" :key="item.id">
            <RouterLink :to="`/inventory/${item.id}`" class="pc-name-link">{{ item.name }}</RouterLink>
            <LevelBar :levels="item.levels" />
          </div>
        </section>
      </div>
    </template>
  </div>
</template>

<style scoped lang="scss">
.quarters {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(2rem, 1fr);
  align-items: end;
  gap: 0.5rem;
  max-width: 720px;
  margin: 0;
  padding: 0;
  list-style: none;

  &__item {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 0.25rem;
  }

  &__value {
    font-size: 0.8rem;
    font-weight: 600;
  }

  &__bar {
    width: 100%;
    max-width: 2.5rem;
    border-bottom: 1px solid var(--border-strong);
    border-radius: 4px 4px 0 0;
    background: var(--warn);
  }

  &__label {
    color: var(--muted);
    font-size: 0.72rem;
    line-height: 1.25;
    text-align: center;
  }
}

.overview-groups {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr));
  gap: 1rem;
  align-items: start;
}
</style>
