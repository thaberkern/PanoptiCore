<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { type LocationQueryValue, useRoute, useRouter } from "vue-router";
import type { ChartTop, ChartView, EmployeeDTO, ImportReportDTO, PeopleFilter } from "@/api/organization";
import EmployeeFormDialog from "@/components/organization/EmployeeFormDialog.vue";
import EmployeePanel from "@/components/organization/EmployeePanel.vue";
import EmployeesTab from "@/components/organization/EmployeesTab.vue";
import OrgChartTab from "@/components/organization/OrgChartTab.vue";
import TeamsTab from "@/components/organization/TeamsTab.vue";
import PageHeader from "@/components/PageHeader.vue";
import { HTab, HTabs } from "@/components/ui";
import { orgError } from "@/organization/errors";
import { useOrgLists } from "@/organization/useOrgLists";

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const { lists, load } = useOrgLists();

/** Raised after every change, so all parts of the page read the data again. */
const revision = ref(0);
const form = ref<{ employee: EmployeeDTO | null } | null>(null);
const status = ref("");
const error = ref("");

type QueryValue = LocationQueryValue | LocationQueryValue[] | undefined;
const single = (value: QueryValue) => (Array.isArray(value) ? value[0] : value) ?? "";
const multiple = (value: QueryValue) => (Array.isArray(value) ? value : [value]).filter((v): v is string => Boolean(v));

/** Tab, view, filters and the open person are part of the URL. */
function setQuery(change: Record<string, string | string[] | undefined>) {
  return router.replace({ query: { ...route.query, ...change } });
}
const tab = computed({
  get: () => (["employees", "teams"].includes(single(route.query.tab)) ? single(route.query.tab) : "chart"),
  set: (value: string) => void setQuery({ tab: value === "chart" ? undefined : value }),
});
const view = computed({
  get: (): ChartView => (route.query.view === "product" ? "product" : "line"),
  set: (value: ChartView) => void setQuery({ view: value === "line" ? undefined : value }),
});
const top = computed({
  get: (): ChartTop => (route.query.top === "capability" ? "capability" : "domain"),
  set: (value: ChartTop) => void setQuery({ top: value === "domain" ? undefined : value }),
});
const filterKey = computed(() =>
  JSON.stringify({
    q: single(route.query.q),
    tag: multiple(route.query.tag),
    location: multiple(route.query.location),
    country: multiple(route.query.country),
  }),
);
/** Based on a string, so other changes of the URL do not trigger a new search. */
const filter = computed({
  get: () => JSON.parse(filterKey.value) as PeopleFilter,
  set: (value: PeopleFilter) =>
    void setQuery({ q: value.q || undefined, tag: value.tag, location: value.location, country: value.country }),
});
const person = computed({
  get: () => single(route.query.person),
  set: (id: string) => void setQuery({ person: id || undefined }),
});

async function loadLists() {
  try {
    await load();
  } catch (err) {
    error.value = orgError(err);
  }
}
onMounted(loadLists);

function changed(message: string) {
  status.value = message;
  revision.value++;
  void loadLists();
}

function onSaved(employee: EmployeeDTO) {
  form.value = null;
  changed(t("org.savedEntry", { name: employee.name }));
}

async function onDeleted(name: string) {
  await setQuery({ person: undefined });
  changed(t("org.deletedEntry", { name }));
}

function onImported(report: ImportReportDTO) {
  changed(
    t("org.import.done", { created: report.created, updated: report.updated, unchanged: report.unchanged, removed: report.removed }),
  );
}
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="t('org.title')" />
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <HTabs v-model="tab" :label="t('org.title')">
      <HTab value="chart" :label="t('org.tabChart')">
        <OrgChartTab v-model:filter="filter" v-model:view="view" v-model:top="top" :lists="lists" :revision="revision" @open="person = $event" />
      </HTab>
      <HTab value="employees" :label="t('org.tabEmployees')">
        <EmployeesTab
          v-model:filter="filter"
          :lists="lists"
          :revision="revision"
          @open="person = $event"
          @create="form = { employee: null }"
          @imported="onImported"
        />
      </HTab>
      <HTab value="teams" :label="t('org.tabTeams')">
        <TeamsTab :teams="lists.teams" @open="person = $event" />
      </HTab>
    </HTabs>
    <EmployeePanel
      v-if="person"
      :employee-id="person"
      :revision="revision"
      :paused="form !== null"
      @close="person = ''"
      @open="person = $event"
      @edit="form = { employee: $event }"
      @deleted="onDeleted"
    />
    <EmployeeFormDialog v-if="form" :employee="form.employee" :lists="lists" @close="form = null" @saved="onSaved" />
  </div>
</template>
