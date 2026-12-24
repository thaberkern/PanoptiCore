<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { type RoadmapDTO, type RoadmapItemDTO, roadmapApi } from "@/api/roadmap";
import ConflictList from "@/components/roadmap/ConflictList.vue";
import TimelineChart from "@/components/roadmap/TimelineChart.vue";
import { HButton, HTable, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { downloadFile } from "@/utils/download";
import { formatDate } from "@/utils/format";
import { lifecycleColor } from "@/utils/lifecycle";
import { groupItems, type GroupKey, PLANNED_TYPES, type Zoom } from "@/utils/roadmap";

const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const { busy, error, run } = useAction();
const PAGE = 200;
const GROUPS: GroupKey[] = ["none", "domain", "capability", "product", "initiative"];
const ONLY = ["", "changes", "deviations", "conflicts"] as const;

const roadmap = ref<RoadmapDTO | null>(null);
const shown = ref(PAGE);
const chart = useTemplateRef("chart");
const isNarrow = window.matchMedia("(max-width: 760px)").matches;

/** All settings are part of the URL, so a view can be linked. */
function setting<T extends string>(key: string, fallback: T) {
  return computed<T>({
    get: () => (typeof route.query[key] === "string" ? (route.query[key] as T) : fallback),
    set: (value) => {
      shown.value = PAGE;
      void router.replace({ query: { ...route.query, [key]: value === fallback ? undefined : value } });
    },
  });
}
const view = setting<"timeline" | "table">("view", isNarrow ? "table" : "timeline");
const zoom = setting<Zoom>("zoom", "quarter");
const groupBy = setting<GroupKey>("group", "domain");
const only = setting<(typeof ONLY)[number]>("only", "");
const type = setting("type", "");
const domain = setting("domain", "");
const capability = setting("capability", "");
const initiative = setting("initiative", "");
const query = setting("q", "");

onMounted(() => run(async (token) => (roadmap.value = await roadmapApi.get(token))));

const names = computed(() => new Map([...(roadmap.value?.groups ?? []), ...(roadmap.value?.initiatives ?? [])].map((g) => [g.id, g.name])));
const groupsOf = (kind: string) =>
  (roadmap.value?.groups ?? []).filter((g) => g.type === kind).sort((a, b) => a.name.localeCompare(b.name));

const selected = computed(() => {
  const wanted = query.value.trim().toLowerCase();
  return (roadmap.value?.items ?? []).filter(
    (item) =>
      (!type.value || item.type === type.value) &&
      (!wanted || item.name.toLowerCase().includes(wanted)) &&
      (!domain.value || item.domains.includes(domain.value)) &&
      (!capability.value || item.capabilities.includes(capability.value)) &&
      (!initiative.value || item.initiatives.includes(initiative.value)),
  );
});
const matches = {
  "": () => true,
  changes: (item: RoadmapItemDTO) => item.changes.length > 0,
  deviations: (item: RoadmapItemDTO) => item.deviation !== null,
  conflicts: (item: RoadmapItemDTO) => item.conflicts > 0,
};
const counts = computed(() => Object.fromEntries(ONLY.map((key) => [key, selected.value.filter(matches[key]).length])));
const items = computed(() => selected.value.filter(matches[only.value] ?? matches[""]));
const visible = computed(() => items.value.slice(0, shown.value));
const groups = computed(() =>
  groupItems(visible.value, groupBy.value, names.value, groupBy.value === "none" ? "" : t(`roadmap.without.${groupBy.value}`)),
);

function nextPhase(item: RoadmapItemDTO) {
  return item.segments.find((s) => s.from > (roadmap.value?.today ?? ""));
}
function exportSvg() {
  if (chart.value) downloadFile(chart.value.toSvg(), "roadmap.svg", "image/svg+xml");
}
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <input v-model.lazy="query" type="search" class="pc-input" :placeholder="t('roadmap.search')" :aria-label="t('roadmap.search')" />
      <select v-model="type" :aria-label="t('roadmap.type')">
        <option value="">{{ t("roadmap.allTypes") }}</option>
        <option v-for="kind in PLANNED_TYPES" :key="kind" :value="kind">{{ kind }}</option>
      </select>
      <select v-model="domain" :aria-label="t('roadmap.group.domain')">
        <option value="">{{ t("roadmap.allDomains") }}</option>
        <option v-for="g in groupsOf('Domain')" :key="g.id" :value="g.id">{{ g.name }}</option>
      </select>
      <select v-model="capability" :aria-label="t('roadmap.group.capability')">
        <option value="">{{ t("roadmap.allCapabilities") }}</option>
        <option v-for="g in groupsOf('Capability')" :key="g.id" :value="g.id">{{ g.name }}</option>
      </select>
      <select v-model="initiative" :aria-label="t('roadmap.group.initiative')">
        <option value="">{{ t("roadmap.allInitiatives") }}</option>
        <option v-for="i in roadmap?.initiatives" :key="i.id" :value="i.id">{{ i.name }}</option>
      </select>
    </div>

    <div class="pc-toolbar">
      <div class="pc-chips" role="group" :aria-label="t('roadmap.hints')">
        <button v-for="key in ONLY" :key="key" type="button" class="pc-chip" :class="{ 'is-active': only === key }" :aria-pressed="only === key" @click="only = key">
          {{ t(`roadmap.only.${key || "all"}`) }} <span class="pc-chip__count">{{ counts[key] }}</span>
        </button>
      </div>
      <span class="pc-toolbar__spacer" />
      <template v-if="view === 'timeline'">
        <select v-model="groupBy" :aria-label="t('roadmap.groupBy')" :title="t('roadmap.groupBy')">
          <option v-for="key in GROUPS" :key="key" :value="key">{{ t(`roadmap.group.${key}`) }}</option>
        </select>
        <div class="pc-seg" role="group" :aria-label="t('roadmap.zoom')">
          <button v-for="z in (['quarter', 'year'] as const)" :key="z" type="button" class="pc-seg__btn" :aria-pressed="zoom === z" @click="zoom = z">
            {{ t(`roadmap.${z}`) }}
          </button>
        </div>
      </template>
      <div class="pc-seg" role="group" :aria-label="t('roadmap.view')">
        <button type="button" class="pc-seg__btn" :aria-pressed="view === 'timeline'" @click="view = 'timeline'">{{ t("roadmap.asTimeline") }}</button>
        <button type="button" class="pc-seg__btn" :aria-pressed="view === 'table'" @click="view = 'table'">{{ t("roadmap.asTable") }}</button>
      </div>
      <HButton v-if="view === 'timeline'" :label="t('roadmap.exportSvg')" variant="secondary" :disabled="items.length === 0" @click="exportSvg" />
    </div>

    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <p v-if="busy" class="pc-hint" role="status">{{ t("common.loading") }}</p>

    <section v-if="only === 'conflicts' && roadmap && roadmap.conflicts.length > 0" class="pc-section">
      <ConflictList :conflicts="roadmap.conflicts" />
    </section>

    <div v-if="roadmap && items.length === 0" class="pc-empty">
      <p class="pc-empty__title">{{ t("roadmap.empty") }}</p>
    </div>
    <TimelineChart v-else-if="roadmap && view === 'timeline'" ref="chart" :groups="groups" :today="roadmap.today" :zoom="zoom" />
    <HTable v-else-if="roadmap">
      <template #head>
        <tr>
          <th>{{ t("roadmap.asset") }}</th>
          <th>{{ t("roadmap.type") }}</th>
          <th>{{ t("roadmap.phase") }}</th>
          <th>{{ t("roadmap.next") }}</th>
          <th>{{ t("roadmap.changes") }}</th>
          <th>{{ t("roadmap.hints") }}</th>
        </tr>
      </template>
      <tr v-for="item in visible" :key="item.id">
        <td>
          <RouterLink :to="{ path: `/inventory/${item.id}`, query: { tab: 'roadmap' } }" class="pc-name-link">{{ item.name }}</RouterLink>
        </td>
        <td class="pc-muted">{{ item.type }}</td>
        <td><HTag :label="t(`lifecycle.${item.phase}`)" :color="lifecycleColor(item.phase)" /></td>
        <td>
          <template v-if="nextPhase(item)">
            {{ t(`lifecycle.${nextPhase(item)!.phase}`) }} {{ t("roadmap.from", { date: formatDate(nextPhase(item)!.from, locale) }) }}
          </template>
          <template v-else>—</template>
        </td>
        <td>
          <div v-for="change in item.changes" :key="change.id">
            {{ t(`roadmap.kind.${change.kind}`) }} · {{ formatDate(change.effective_date, locale) }}
            <template v-if="change.successors.length > 0"> · {{ change.asset.name }} → {{ change.successors.map((s) => s.name).join(", ") }}</template>
            <div v-if="change.initiative" class="pc-muted">{{ change.initiative.name }}</div>
          </div>
          <template v-if="item.changes.length === 0">—</template>
        </td>
        <td>
          <div v-if="item.deviation">{{ t("roadmap.deviation", { phase: t(`lifecycle.${item.deviation.phase}`), date: formatDate(item.deviation.since, locale) }) }}</div>
          <div v-if="item.conflicts > 0">{{ t("roadmap.conflictCount", { count: item.conflicts }, item.conflicts) }}</div>
        </td>
      </tr>
    </HTable>
    <HButton
      v-if="items.length > visible.length"
      :label="t('roadmap.showMore', { count: items.length - visible.length })"
      variant="secondary"
      @click="shown += PAGE"
    />
  </div>
</template>
