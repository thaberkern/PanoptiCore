<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { HButton, HTable, HTag } from "@/components/ui";
import { type EmployeeDTO, type ImportReportDTO, orgApi, type PeopleFilter } from "@/api/organization";
import { countryName } from "@/organization/countries";
import { employeesToCsv } from "@/organization/csv";
import { orgError } from "@/organization/errors";
import type { OrgLists } from "@/organization/useOrgLists";
import { useAuthStore } from "@/stores/auth";
import { downloadFile } from "@/utils/download";
import EmployeeImportDialog from "./EmployeeImportDialog.vue";
import PeopleFilterBar from "./PeopleFilterBar.vue";

const filter = defineModel<PeopleFilter>("filter", { required: true });
const props = defineProps<{ lists: OrgLists; revision: number }>();
const emit = defineEmits<{ open: [employeeId: string]; create: []; imported: [report: ImportReportDTO] }>();

const PAGE_SIZE = 50;

const { t, locale } = useI18n();
const authStore = useAuthStore();
const employees = ref<EmployeeDTO[]>([]);
const total = ref(0);
const loading = ref(true);
const exporting = ref(false);
const importing = ref(false);
const error = ref("");

let requestId = 0;
async function load(append = false) {
  if (!authStore.accessToken) return;
  const id = ++requestId;
  loading.value = true;
  error.value = "";
  try {
    const page = await orgApi.listEmployees(authStore.accessToken, filter.value, PAGE_SIZE, append ? employees.value.length : 0);
    if (id !== requestId) return;
    employees.value = append ? [...employees.value, ...page.items] : page.items;
    total.value = page.total;
  } catch (err) {
    if (id === requestId) error.value = orgError(err);
  } finally {
    if (id === requestId) loading.value = false;
  }
}

let debounce: ReturnType<typeof setTimeout> | undefined;
watch(filter, () => {
  clearTimeout(debounce);
  debounce = setTimeout(() => void load(), 200);
});
watch(() => props.revision, () => void load());
onMounted(load);
onBeforeUnmount(() => clearTimeout(debounce));

async function fetchAll(token: string, selection: PeopleFilter): Promise<EmployeeDTO[]> {
  const all: EmployeeDTO[] = [];
  for (;;) {
    const page = await orgApi.listEmployees(token, selection, 200, all.length);
    all.push(...page.items);
    if (page.items.length === 0 || all.length >= page.total) return all;
  }
}

async function exportCsv() {
  if (!authStore.accessToken || exporting.value) return;
  exporting.value = true;
  error.value = "";
  try {
    const all = await fetchAll(authStore.accessToken, { q: "", tag: [], location: [], country: [] });
    const selected = total.value < all.length ? await fetchAll(authStore.accessToken, filter.value) : all;
    downloadFile("\uFEFF" + employeesToCsv(selected, all, props.lists.teams), "employees.csv", "text/csv;charset=utf-8");
  } catch (err) {
    error.value = orgError(err);
  } finally {
    exporting.value = false;
  }
}

function onImported(report: ImportReportDTO) {
  importing.value = false;
  emit("imported", report);
}
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <span class="pc-toolbar__label" role="status">{{ t("org.people", { count: total }, total) }}</span>
      <span class="pc-toolbar__spacer" />
      <HButton :label="t('org.export')" variant="secondary" :loading="exporting" :disabled="total === 0" @click="exportCsv" />
      <template v-if="authStore.canEdit">
        <HButton :label="t('org.import.open')" variant="secondary" @click="importing = true" />
        <HButton :label="t('org.newEmployee')" @click="emit('create')" />
      </template>
    </div>
    <div class="pc-toolbar"><PeopleFilterBar v-model="filter" :lists="lists" /></div>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <HTable :is-empty="employees.length === 0 && !loading">
      <template #head>
        <tr>
          <th>{{ t("org.name") }}</th>
          <th>{{ t("org.role") }}</th>
          <th>{{ t("org.homeTeam") }}</th>
          <th>{{ t("org.supervisor") }}</th>
          <th>{{ t("org.location") }}</th>
          <th>{{ t("org.tags") }}</th>
        </tr>
      </template>
      <tr v-for="e in employees" :key="e.id" class="pc-row-link" @click="emit('open', e.id)">
        <td>
          <button type="button" class="employees__name pc-name-link" @click.stop="emit('open', e.id)">{{ e.name }}</button>
          <div class="pc-muted employees__small">{{ e.email }}</div>
        </td>
        <td>{{ e.role?.name ?? "—" }}</td>
        <td>
          {{ e.teams.find((team) => team.is_home)?.name ?? "—" }}
          <div v-if="e.teams.some((team) => !team.is_home)" class="pc-muted employees__small">
            {{ t("org.alsoIn", { teams: e.teams.filter((team) => !team.is_home).map((team) => team.name).join(", ") }) }}
          </div>
        </td>
        <td>{{ e.supervisor?.name ?? "—" }}</td>
        <td>
          {{ e.location?.name ?? "—" }}
          <div v-if="e.location" class="pc-muted employees__small">{{ countryName(e.location.country_code, locale) }}</div>
        </td>
        <td>
          <div class="employees__tags"><HTag v-for="tag in e.tags" :key="tag.id" :label="tag.name" /></div>
        </td>
      </tr>
      <template #empty>
        <p class="pc-empty pc-empty__text">{{ t("org.emptyEmployees") }}</p>
      </template>
    </HTable>
    <div v-if="employees.length < total">
      <HButton
        :label="t('inventory.loadMoreChildren', { loaded: employees.length, total })"
        variant="secondary"
        size="sm"
        :loading="loading"
        @click="load(true)"
      />
    </div>
    <EmployeeImportDialog v-if="importing" @close="importing = false" @imported="onImported" />
  </div>
</template>

<style scoped lang="scss">
.employees {
  &__name {
    padding: 0;
    border: none;
    background: none;
    font: inherit;
    font-weight: 500;
    text-align: left;
    cursor: pointer;
  }

  &__small {
    font-size: 0.78rem;
  }

  &__tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
}
</style>
