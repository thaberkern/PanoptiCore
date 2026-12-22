<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { HButton, HTable, HTag } from "@/components/ui";
import { ApiError } from "@/api/client";
import { type ImportIssueDTO, type ImportReportDTO, orgApi } from "@/api/organization";
import { vModalEscape } from "@/composables/vModalEscape";
import { CSV_COLUMNS, decodeCsv } from "@/organization/csv";
import { orgError } from "@/organization/errors";
import { useAuthStore } from "@/stores/auth";

/** CSV import. Every change of file or mapping runs a dry run first; only its result can be imported. */
const emit = defineEmits<{ close: []; imported: [report: ImportReportDTO] }>();

const MAX_ROWS = 100;
const ACTION_COLORS = { created: "success", updated: "info", removed: "danger" } as const;

const { t, te } = useI18n();
const authStore = useAuthStore();

const fileName = ref("");
const content = ref("");
const mapping = ref<Record<string, string>>();
const removeMissing = ref(false);
const report = ref<ImportReportDTO | null>(null);
const busy = ref(false);
const error = ref("");

const changeCount = computed(() => (report.value ? report.value.created + report.value.updated + report.value.removed : 0));
const errors = computed(() => [...(report.value?.errors ?? [])].sort((a, b) => a.row - b.row));
const ignoredHeaders = computed(() => {
  const used = Object.values(mapping.value ?? {});
  return (report.value?.headers ?? []).filter((h) => !used.includes(h));
});
const canImport = computed(() => report.value !== null && report.value.errors.length === 0 && changeCount.value > 0 && !busy.value);

async function run(dryRun: boolean) {
  if (!authStore.accessToken || !content.value) return;
  busy.value = true;
  error.value = "";
  try {
    const result = await orgApi.importEmployees(authStore.accessToken, {
      content: content.value,
      mapping: mapping.value,
      dry_run: dryRun,
      remove_missing: removeMissing.value,
    });
    if (dryRun) {
      report.value = result;
      mapping.value = result.mapping;
    } else {
      emit("imported", result);
    }
  } catch (err) {
    if (dryRun) report.value = null;
    error.value = err instanceof ApiError && err.status === 400 ? t("org.import.failed", { detail: err.message }) : orgError(err);
  } finally {
    busy.value = false;
  }
}

async function onFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (!file) return;
  fileName.value = file.name;
  content.value = decodeCsv(await file.arrayBuffer());
  mapping.value = undefined;
  report.value = null;
  await run(true);
}

function setColumn(column: string, header: string) {
  // An empty header ignores the column instead of matching it by name again.
  const all = Object.fromEntries(CSV_COLUMNS.map((c) => [c, mapping.value?.[c] ?? ""]));
  mapping.value = { ...all, [column]: header };
  void run(true);
}

function issueText(issue: ImportIssueDTO): string {
  const key = `org.import.issues.${issue.code}`;
  return te(key) ? t(key, { value: issue.value ?? "" }) : issue.message;
}

function columnLabel(field: string | undefined): string {
  return field ? t(`org.import.columns.${field === "manager" ? "manager_email" : field}`) : "";
}
</script>

<template>
  <div class="pc-modal-backdrop">
    <form
      v-modal-escape="() => emit('close')"
      class="pc-modal pc-modal--wide"
      role="dialog"
      aria-modal="true"
      aria-labelledby="employee-import-title"
      @submit.prevent="run(false)"
    >
      <div class="pc-modal__head">
        <h2 id="employee-import-title" class="pc-modal__title">{{ t("org.import.title") }}</h2>
      </div>
      <label class="pc-field">
        <span>{{ t("org.import.file") }}</span>
        <input type="file" accept=".csv,text/csv" class="pc-input" @change="onFile" />
        <span class="pc-hint">{{ t("org.import.fileHint", { columns: CSV_COLUMNS.join(", ") }) }}</span>
      </label>
      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>

      <template v-if="report">
        <details class="employee-import__mapping" :open="report.errors.some((e) => e.code === 'COLUMN_MISSING')">
          <summary>{{ t("org.import.mapping") }}</summary>
          <div class="employee-import__columns">
            <label v-for="column in CSV_COLUMNS" :key="column" class="pc-field">
              <span>{{ columnLabel(column) }}</span>
              <select :value="mapping?.[column] ?? ''" @change="setColumn(column, ($event.target as HTMLSelectElement).value)">
                <option value="">{{ t("org.import.ignore") }}</option>
                <option v-for="h in report.headers" :key="h" :value="h">{{ h }}</option>
              </select>
            </label>
          </div>
        </details>
        <p v-if="ignoredHeaders.length > 0" class="pc-alert pc-alert--warn">
          {{ t("org.import.ignored", { columns: ignoredHeaders.join(", ") }) }}
        </p>
        <div v-if="authStore.canDelete">
          <label class="pc-check">
            <input v-model="removeMissing" type="checkbox" @change="run(true)" />
            <span>{{ t("org.import.removeMissing") }}</span>
          </label>
          <p class="pc-hint employee-import__hint">{{ t("org.import.removeMissingHint") }}</p>
        </div>

        <p class="employee-import__summary" role="status">
          {{ t("org.import.summary", { created: report.created, updated: report.updated, unchanged: report.unchanged, removed: report.removed }) }}
        </p>
        <template v-if="report.errors.length > 0">
          <p class="pc-alert pc-alert--err" role="alert">{{ t("org.import.errors", { count: report.errors.length }, report.errors.length) }}</p>
          <HTable>
            <template #head>
              <tr>
                <th>{{ t("org.import.row") }}</th>
                <th>{{ t("org.import.column") }}</th>
                <th>{{ t("org.import.problem") }}</th>
              </tr>
            </template>
            <tr v-for="(issue, i) in errors.slice(0, MAX_ROWS)" :key="i">
              <td>{{ issue.row || "—" }}</td>
              <td>{{ columnLabel(issue.field) }}</td>
              <td>{{ issueText(issue) }}</td>
            </tr>
          </HTable>
        </template>
        <HTable v-else-if="report.changes.length > 0">
          <template #head>
            <tr>
              <th>{{ t("org.import.action") }}</th>
              <th>{{ t("org.name") }}</th>
              <th>{{ t("org.email") }}</th>
            </tr>
          </template>
          <tr v-for="change in report.changes.slice(0, MAX_ROWS)" :key="`${change.action}-${change.email}`">
            <td><HTag :label="t(`org.import.actions.${change.action}`)" :color="ACTION_COLORS[change.action]" /></td>
            <td>{{ change.name }}</td>
            <td>{{ change.email }}</td>
          </tr>
        </HTable>
        <p v-if="Math.max(report.errors.length, report.errors.length ? 0 : report.changes.length) > MAX_ROWS" class="pc-hint">
          {{ t("org.import.more", { count: MAX_ROWS }) }}
        </p>
      </template>

      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('close')" />
        <HButton :label="t('org.import.run', { count: changeCount }, changeCount)" type="submit" :disabled="!canImport" :loading="busy" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.employee-import {
  &__mapping summary {
    font-size: 0.875rem;
    font-weight: 500;
    cursor: pointer;
  }

  &__columns {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
    gap: 0.75rem;
    margin-top: 0.75rem;
  }

  &__hint {
    margin: 0.25rem 0 0;
  }

  &__summary {
    margin: 0;
    font-size: 0.9rem;
    font-weight: 500;
  }
}
</style>
