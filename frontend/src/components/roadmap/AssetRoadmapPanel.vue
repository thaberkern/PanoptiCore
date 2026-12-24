<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import type { ComponentDTO } from "@/api/client";
import { type AssetRoadmapDTO, type PlannedChangeDTO, roadmapApi } from "@/api/roadmap";
import ChangeList from "@/components/roadmap/ChangeList.vue";
import ConflictList from "@/components/roadmap/ConflictList.vue";
import TimelineChart from "@/components/roadmap/TimelineChart.vue";
import { useAction } from "@/composables/useAction";
import { useAuthStore } from "@/stores/auth";
import { formatDate } from "@/utils/format";
import { today } from "@/utils/roadmap";

/** Tab "Roadmap" of a Fact Sheet: changes of an initiative or the plan of an asset. */
const props = defineProps<{ component: ComponentDTO }>();
const emit = defineEmits<{ changed: [] }>();

const { t, locale } = useI18n();
const authStore = useAuthStore();
const { error, run } = useAction();
const asset = ref<AssetRoadmapDTO | null>(null);
const changes = ref<PlannedChangeDTO[] | null>(null);
const isInitiative = computed(() => props.component.type === "Initiative");

function load() {
  return run(async (token) => {
    const { id } = props.component;
    if (isInitiative.value) {
      changes.value = (await roadmapApi.initiativeChanges(token, id)).items;
      return;
    }
    asset.value = await roadmapApi.asset(token, id);
    changes.value = asset.value.changes;
  });
}
watch([() => props.component.id, () => props.component.version], load, { immediate: true });

async function onChanged() {
  await load();
  emit("changed");
}

const groups = computed(() => {
  const plan = asset.value;
  if (!plan) return [];
  const item = {
    ...props.component,
    phase: props.component.lifecycle_phase,
    segments: plan.segments,
    changes: plan.changes.filter((c) => !c.done_at),
    deviation: plan.deviation,
    conflicts: plan.conflicts.length,
    domains: [],
    capabilities: [],
    products: [],
    initiatives: [],
  };
  return [{ id: "", name: "", items: [item] }];
});
</script>

<template>
  <div class="pc-page">
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <template v-if="asset">
      <TimelineChart :groups="groups" :today="today()" zoom="quarter" hide-names />
      <p v-if="asset.deviation" class="pc-alert pc-alert--warn">
        {{ t("roadmap.deviation", { phase: t(`lifecycle.${asset.deviation.phase}`), date: formatDate(asset.deviation.since, locale) }) }}
      </p>
      <section v-if="asset.conflicts.length > 0" class="pc-section">
        <h3 class="pc-section__title">{{ t("roadmap.only.conflicts") }}</h3>
        <ConflictList :conflicts="asset.conflicts" />
      </section>
      <dl v-if="asset.predecessors.length + asset.successors.length > 0" class="pc-kv">
        <template v-for="kind in (['predecessors', 'successors'] as const)" :key="kind">
          <template v-if="asset[kind].length > 0">
            <dt>{{ t(`roadmap.${kind}`) }}</dt>
            <dd>
              <template v-for="(a, i) in asset[kind]" :key="a.id">
                <template v-if="i > 0">, </template>
                <RouterLink :to="{ path: `/inventory/${a.id}`, query: { tab: 'roadmap' } }" class="pc-name-link">{{ a.name }}</RouterLink>
              </template>
            </dd>
          </template>
        </template>
      </dl>
    </template>
    <ChangeList
      v-if="changes"
      :changes="changes"
      :owner="isInitiative ? { kind: 'initiatives', id: component.id } : undefined"
      :can-edit="authStore.canEdit"
      @changed="onChanged"
    />
  </div>
</template>
