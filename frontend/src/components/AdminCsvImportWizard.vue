<script setup lang="ts">
import {
  OnyxButton,
  OnyxCard,
  OnyxHeadline,
  OnyxInput,
  OnyxTable,
  OnyxTag,
} from "sit-onyx";
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  apiClient,
  type AttributeDefinitionDTO,
  type CapabilityLevelDTO,
  type CSVImportReportDTO,
  type CSVImportTemplateDTO,
  type CSVMappingConfigDTO,
  type CSVParseResponseDTO,
  type ElementTypeDTO,
  type MetaType,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";
import { sanitizeCSVCell } from "@/utils/csvSanitize";

const props = defineProps<{
  metaTypes: MetaType[];
  levels: CapabilityLevelDTO[];
  elementTypes: ElementTypeDTO[];
  attributes: AttributeDefinitionDTO[];
}>();

const { t } = useI18n();
const authStore = useAuthStore();

const step = ref<1 | 2 | 3 | 4>(1);
const metaTypeKey = ref("Capability");
const hierarchyMode = ref<"wide" | "parent_ref" | "flat">("wide");
const duplicateStrategy = ref<"upsert" | "skip">("upsert");

const templates = ref<CSVImportTemplateDTO[]>([]);
const selectedTemplateId = ref("");
const templateName = ref("");

const parsed = ref<CSVParseResponseDTO | null>(null);
const columnMapping = ref<Record<string, string>>({});
const defaultValues = ref<Record<string, unknown>>({});
const distinctValues = ref<Record<string, { value: string; count: number }[]>>({});
const valueMapping = ref<Record<string, Record<string, string>>>({});

const report = ref<CSVImportReportDTO | null>(null);
const busy = ref(false);
const statusMessage = ref("");
const errorMessage = ref("");

const applicableElementTypes = computed(() =>
  props.elementTypes.filter((et) => et.meta_type_key === metaTypeKey.value),
);

const applicableAttributes = computed(() =>
  props.attributes.filter((a) => a.assignments.some((as) => as.meta_type_key === metaTypeKey.value)),
);

const targetFieldOptions = computed<{ key: string; label: string }[]>(() => {
  const opts: { key: string; label: string }[] = [];
  if (metaTypeKey.value === "Capability" && hierarchyMode.value === "wide") {
    for (const lvl of props.levels) {
      opts.push({ key: `level_${lvl.level_number}`, label: `${lvl.name} (Level ${lvl.level_number})` });
    }
  } else if (metaTypeKey.value === "Capability" && hierarchyMode.value === "parent_ref") {
    opts.push({ key: "name", label: t("inventory.colName") });
    opts.push({ key: "level_number", label: t("admin.levelNumber") });
    opts.push({ key: "parent_ref", label: "Parent Capability Name" });
  } else {
    opts.push({ key: "name", label: t("inventory.colName") });
  }

  opts.push({ key: "description", label: t("inventory.colDescription") });
  opts.push({ key: "lifecycle_phase", label: t("inventory.colLifecycle") });
  if (applicableElementTypes.value.length > 0) {
    opts.push({ key: "element_type_id", label: `${t("admin.tabElementTypes")} *` });
  }
  opts.push({ key: "tags", label: "Tags" });

  for (const attr of applicableAttributes.value) {
    opts.push({ key: `attr:${attr.key}`, label: attr.label });
  }
  return opts;
});

interface DiscreteFieldMeta {
  fieldKey: string;
  label: string;
  allowedOptions: { value: string; label: string }[];
  rawValues: { value: string; count: number }[];
}

const discreteFieldsForPhase3 = computed<DiscreteFieldMeta[]>(() => {
  const out: DiscreteFieldMeta[] = [];
  const check = (fieldKey: string, label: string, allowed: { value: string; label: string }[]) => {
    const raw = distinctValues.value[fieldKey];
    if (raw && raw.length > 0) {
      out.push({ fieldKey, label, allowedOptions: allowed, rawValues: raw });
    }
  };

  if (metaTypeKey.value === "Capability" && props.levels.length > 0) {
    check(
      "level_number",
      t("admin.tabLevels"),
      props.levels.map((l) => ({ value: String(l.level_number), label: `L${l.level_number} — ${l.name}` })),
    );
  }

  check(
    "lifecycle_phase",
    t("inventory.colLifecycle"),
    ["Plan", "PhaseIn", "Active", "PhaseOut", "EndOfLife"].map((p) => ({ value: p, label: p })),
  );

  if (applicableElementTypes.value.length > 0) {
    check(
      "element_type_id",
      t("admin.tabElementTypes"),
      applicableElementTypes.value.map((et) => ({ value: et.id, label: et.label })),
    );
  }

  for (const attr of applicableAttributes.value) {
    if (attr.field_type === "select" || attr.field_type === "radio" || attr.field_type === "multiselect") {
      check(
        `attr:${attr.key}`,
        attr.label,
        attr.options.map((o) => ({ value: o.value, label: o.label })),
      );
    } else if (attr.field_type === "checkbox") {
      check(`attr:${attr.key}`, attr.label, [
        { value: "true", label: "True / Ja" },
        { value: "false", label: "False / Nein" },
      ]);
    }
  }
  return out;
});

function mappedCountForField(df: DiscreteFieldMeta): number {
  const map = valueMapping.value[df.fieldKey] ?? {};
  return df.rawValues.filter((rv) => Boolean(map[rv.value])).length;
}

function smartAutoMatch(fieldKey: string, rawVal: string, allowed: { value: string; label: string }[]): string {
  const low = rawVal.trim().toLowerCase();
  if (!low) return "";

  const exact = allowed.find(
    (opt) => opt.value.toLowerCase() === low || opt.label.toLowerCase() === low,
  );
  if (exact) return exact.value;

  if (fieldKey === "lifecycle_phase") {
    const deMap: Record<string, string> = {
      planung: "Plan",
      geplant: "Plan",
      einführung: "PhaseIn",
      aktiv: "Active",
      "in betrieb": "Active",
      produktiv: "Active",
      abkündigung: "PhaseOut",
      abgekündigt: "PhaseOut",
      auslaufend: "PhaseOut",
      eingestellt: "EndOfLife",
      eol: "EndOfLife",
    };
    if (deMap[low]) return deMap[low];
  }

  if (fieldKey === "level_number") {
    const numMatch = low.match(/\d+/);
    if (numMatch && allowed.some((o) => o.value === numMatch[0])) {
      return numMatch[0];
    }
  }

  if (allowed.some((o) => o.value === "true") && allowed.some((o) => o.value === "false")) {
    if (["ja", "yes", "1", "wahr", "x"].includes(low)) return "true";
    if (["nein", "no", "0", "falsch"].includes(low)) return "false";
  }

  return "";
}

async function loadTemplates() {
  if (!authStore.accessToken) return;
  try {
    const res = await apiClient.listCSVTemplates(authStore.accessToken);
    templates.value = res.items;
  } catch {
    // non-fatal
  }
}

function applyTemplate() {
  const tpl = templates.value.find((tItem) => tItem.id === selectedTemplateId.value);
  if (!tpl) return;
  metaTypeKey.value = tpl.meta_type_key;
  hierarchyMode.value = tpl.hierarchy_mode;
  duplicateStrategy.value = tpl.duplicate_strategy;
  columnMapping.value = { ...tpl.column_mapping };
  valueMapping.value = JSON.parse(JSON.stringify(tpl.value_mapping ?? {}));
  defaultValues.value = { ...(tpl.default_values ?? {}) };
}

function autoMapHeaders(headers: string[]) {
  const next: Record<string, string> = { ...columnMapping.value };
  for (const h of headers) {
    if (next[h]) continue;
    const norm = h.toLowerCase().replace(/[^a-z0-9]/g, "");
    const match = targetFieldOptions.value.find((opt) => {
      const k = opt.key.toLowerCase().replace(/[^a-z0-9]/g, "");
      const l = opt.label.toLowerCase().replace(/[^a-z0-9]/g, "");
      return norm === k || norm === l;
    });
    if (match) {
      next[h] = match.key;
    } else {
      next[h] = "";
    }
  }
  columnMapping.value = next;

  // Pre-fill default element_type_id if mandatory
  if (!defaultValues.value.element_type_id && applicableElementTypes.value.length > 0) {
    defaultValues.value = {
      ...defaultValues.value,
      element_type_id: applicableElementTypes.value[0].id,
    };
  }
}

async function handleFileSelect(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file || !authStore.accessToken) return;
  busy.value = true;
  errorMessage.value = "";
  statusMessage.value = "";
  try {
    const text = await file.text();
    const res = await apiClient.parseCSVImport(authStore.accessToken, file.name, text);
    parsed.value = res;
    autoMapHeaders(res.headers);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to parse CSV";
  } finally {
    busy.value = false;
    input.value = "";
  }
}

async function goToPhase3() {
  if (!authStore.accessToken || !parsed.value) return;
  busy.value = true;
  errorMessage.value = "";
  try {
    const res = await apiClient.getCSVDistinctValues(
      authStore.accessToken,
      parsed.value.session_id,
      columnMapping.value,
    );
    distinctValues.value = res.fields;

    // Auto-match case-insensitive & common DE/EN values for discrete fields
    const nextVM: Record<string, Record<string, string>> = { ...valueMapping.value };
    for (const df of discreteFieldsForPhase3.value) {
      const fieldMap = { ...(nextVM[df.fieldKey] ?? {}) };
      for (const rv of df.rawValues) {
        if (fieldMap[rv.value]) continue;
        const matched = smartAutoMatch(df.fieldKey, rv.value, df.allowedOptions);
        if (matched) fieldMap[rv.value] = matched;
      }
      nextVM[df.fieldKey] = fieldMap;
    }
    valueMapping.value = nextVM;
    step.value = 3;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to extract distinct values";
  } finally {
    busy.value = false;
  }
}

function buildConfig(): CSVMappingConfigDTO {
  return {
    meta_type_key: metaTypeKey.value,
    hierarchy_mode: metaTypeKey.value === "Capability" ? hierarchyMode.value : "flat",
    duplicate_strategy: duplicateStrategy.value,
    column_mapping: columnMapping.value,
    value_mapping: valueMapping.value,
    default_values: defaultValues.value,
  };
}

async function goToPhase4() {
  if (!authStore.accessToken || !parsed.value) return;
  busy.value = true;
  errorMessage.value = "";
  statusMessage.value = "";
  try {
    report.value = await apiClient.validateCSVImport(
      authStore.accessToken,
      parsed.value.session_id,
      buildConfig(),
    );
    step.value = 4;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Validation failed";
  } finally {
    busy.value = false;
  }
}

async function handleExecuteImport() {
  if (!authStore.accessToken || !parsed.value) return;
  busy.value = true;
  errorMessage.value = "";
  try {
    report.value = await apiClient.executeCSVImport(
      authStore.accessToken,
      parsed.value.session_id,
      buildConfig(),
    );
    statusMessage.value = t("csvImport.completedNotice");
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Import failed";
  } finally {
    busy.value = false;
  }
}

async function handleSaveTemplate() {
  if (!authStore.accessToken || !templateName.value.trim()) return;
  try {
    await apiClient.saveCSVTemplate(authStore.accessToken, {
      name: templateName.value.trim(),
      ...buildConfig(),
    });
    templateName.value = "";
    statusMessage.value = t("csvImport.templateSaved");
    await loadTemplates();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save template";
  }
}

function downloadErrorCsv() {
  if (!report.value?.issues.length) return;
  const lines = [
    "row,message",
    ...report.value.issues.map((i) => `${i.row},${sanitizeCSVCell(i.message)}`),
  ];
  const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = "csv-import-errors.csv";
  a.click();
  URL.revokeObjectURL(url);
}

function setValueMap(fieldKey: string, rawVal: string, targetVal: string) {
  valueMapping.value = {
    ...valueMapping.value,
    [fieldKey]: {
      ...(valueMapping.value[fieldKey] ?? {}),
      [rawVal]: targetVal,
    },
  };
}

onMounted(loadTemplates);
</script>

<template>
  <div class="csv-wiz">
    <!-- Phase indicator -->
    <div class="csv-wiz__steps">
      <OnyxTag :label="`1. ${t('csvImport.phase1')}`" :color="step === 1 ? 'primary' : step > 1 ? 'success' : 'neutral'" />
      <span>→</span>
      <OnyxTag :label="`2. ${t('csvImport.phase2')}`" :color="step === 2 ? 'primary' : step > 2 ? 'success' : 'neutral'" />
      <span>→</span>
      <OnyxTag :label="`3. ${t('csvImport.phase3')}`" :color="step === 3 ? 'primary' : step > 3 ? 'success' : 'neutral'" />
      <span>→</span>
      <OnyxTag :label="`4. ${t('csvImport.phase4')}`" :color="step === 4 ? 'primary' : 'neutral'" />
    </div>

    <p v-if="statusMessage" class="csv-wiz__status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="csv-wiz__error">{{ errorMessage }}</p>

    <!-- PHASE 1: Upload -->
    <OnyxCard v-if="step === 1" class="csv-wiz__card">
      <OnyxHeadline is="h2">1. {{ t("csvImport.phase1") }}</OnyxHeadline>
      <div class="csv-wiz__grid">
        <label class="csv-wiz__field">
          <span>{{ t("csvImport.targetType") }}</span>
          <select v-model="metaTypeKey" class="csv-wiz__select">
            <option v-for="mt in metaTypes" :key="mt.key" :value="mt.key">{{ mt.label }}</option>
          </select>
        </label>

        <label v-if="metaTypeKey === 'Capability'" class="csv-wiz__field">
          <span>{{ t("csvImport.hierarchyMode") }}</span>
          <select v-model="hierarchyMode" class="csv-wiz__select">
            <option value="wide">{{ t("csvImport.modeWide") }}</option>
            <option value="parent_ref">{{ t("csvImport.modeParentRef") }}</option>
          </select>
        </label>

        <label class="csv-wiz__field">
          <span>{{ t("csvImport.duplicateStrategy") }}</span>
          <select v-model="duplicateStrategy" class="csv-wiz__select">
            <option value="upsert">{{ t("csvImport.strategyUpsert") }}</option>
            <option value="skip">{{ t("csvImport.strategySkip") }}</option>
          </select>
        </label>

        <label v-if="templates.length > 0" class="csv-wiz__field">
          <span>{{ t("csvImport.loadTemplate") }}</span>
          <select v-model="selectedTemplateId" class="csv-wiz__select" @change="applyTemplate">
            <option value="">—</option>
            <option v-for="tpl in templates" :key="tpl.id" :value="tpl.id">{{ tpl.name }} ({{ tpl.meta_type_key }})</option>
          </select>
        </label>
      </div>

      <div class="csv-wiz__upload-row">
        <label class="csv-wiz__upload-btn">
          <span>{{ t("csvImport.selectFile") }}</span>
          <input type="file" accept=".csv,text/csv" hidden @change="handleFileSelect" />
        </label>
        <span v-if="parsed">
          <strong>{{ parsed.filename }}</strong> ({{ parsed.row_count }} {{ t("csvImport.rows") }}, Delimiter: <code>{{ parsed.delimiter }}</code>)
        </span>
      </div>

      <OnyxTable v-if="parsed" striped>
        <template #head>
          <tr>
            <th v-for="h in parsed.headers" :key="h">{{ h }}</th>
          </tr>
        </template>
        <tr v-for="(r, idx) in parsed.preview" :key="idx">
          <td v-for="(cell, cIdx) in r" :key="cIdx">{{ cell }}</td>
        </tr>
      </OnyxTable>

      <div class="csv-wiz__nav">
        <OnyxButton :label="t('csvImport.nextToColumns')" :disabled="!parsed" @click="step = 2" />
      </div>
    </OnyxCard>

    <!-- PHASE 2: Column Mapping -->
    <OnyxCard v-if="step === 2 && parsed" class="csv-wiz__card">
      <OnyxHeadline is="h2">2. {{ t("csvImport.phase2") }}</OnyxHeadline>
      <OnyxTable striped>
        <template #head>
          <tr>
            <th>{{ t("csvImport.csvColumn") }}</th>
            <th>{{ t("csvImport.sampleValue") }}</th>
            <th>{{ t("csvImport.targetField") }}</th>
          </tr>
        </template>
        <tr v-for="(h, idx) in parsed.headers" :key="h">
          <td><strong>{{ h }}</strong></td>
          <td><code>{{ parsed.preview[0]?.[idx] || "—" }}</code></td>
          <td>
            <select v-model="columnMapping[h]" class="csv-wiz__select">
              <option value="">{{ t("csvImport.ignoreColumn") }}</option>
              <option v-for="opt in targetFieldOptions" :key="opt.key" :value="opt.key">
                {{ opt.label }}
              </option>
            </select>
          </td>
        </tr>
      </OnyxTable>

      <!-- Default fallback values for mandatory fields -->
      <div class="csv-wiz__grid">
        <label v-if="applicableElementTypes.length > 0" class="csv-wiz__field">
          <span>{{ t("csvImport.defaultElementType") }}</span>
          <select v-model="defaultValues.element_type_id" class="csv-wiz__select">
            <option value="">—</option>
            <option v-for="et in applicableElementTypes" :key="et.id" :value="et.id">{{ et.label }}</option>
          </select>
        </label>
        <label class="csv-wiz__field">
          <span>{{ t("csvImport.defaultLifecycle") }}</span>
          <select v-model="defaultValues.lifecycle_phase" class="csv-wiz__select">
            <option value="Active">Active</option>
            <option value="Plan">Plan</option>
            <option value="PhaseIn">PhaseIn</option>
            <option value="PhaseOut">PhaseOut</option>
            <option value="EndOfLife">EndOfLife</option>
          </select>
        </label>
      </div>

      <div class="csv-wiz__nav">
        <OnyxButton :label="t('csvImport.back')" mode="outline" @click="step = 1" />
        <OnyxButton :label="t('csvImport.nextToValues')" :loading="busy" @click="goToPhase3" />
      </div>
    </OnyxCard>

    <!-- PHASE 3: Value Mapping -->
    <OnyxCard v-if="step === 3" class="csv-wiz__card">
      <OnyxHeadline is="h2">3. {{ t("csvImport.phase3") }}</OnyxHeadline>
      <p v-if="discreteFieldsForPhase3.length === 0">{{ t("csvImport.noDiscreteFields") }}</p>

      <div v-for="df in discreteFieldsForPhase3" :key="df.fieldKey" class="csv-wiz__val-group">
        <div class="csv-wiz__val-header">
          <h3>{{ df.label }}</h3>
          <OnyxTag
            :label="t('csvImport.progressMapped', { mapped: mappedCountForField(df), total: df.rawValues.length })"
            :color="mappedCountForField(df) === df.rawValues.length ? 'success' : 'warning'"
            density="compact"
          />
        </div>
        <OnyxTable striped>
          <template #head>
            <tr>
              <th>{{ t("csvImport.csvRawValue") }}</th>
              <th>{{ t("csvImport.occurrences") }}</th>
              <th>{{ t("csvImport.mappedValue") }}</th>
              <th>Status</th>
            </tr>
          </template>
          <tr v-for="rv in df.rawValues" :key="rv.value">
            <td>
              <code v-if="rv.value">{{ rv.value }}</code>
              <em v-else>({{ t("csvImport.emptyCell") }})</em>
            </td>
            <td>{{ rv.count }} {{ t("csvImport.rows") }}</td>
            <td>
              <select
                :value="valueMapping[df.fieldKey]?.[rv.value] ?? ''"
                class="csv-wiz__select"
                @change="setValueMap(df.fieldKey, rv.value, ($event.target as HTMLSelectElement).value)"
              >
                <option value="">— {{ t("csvImport.unmapped") }} —</option>
                <option v-for="opt in df.allowedOptions" :key="opt.value" :value="opt.value">
                  {{ opt.label }}
                </option>
              </select>
            </td>
            <td>
              <OnyxTag
                :label="valueMapping[df.fieldKey]?.[rv.value] ? t('csvImport.mappedBadge') : t('csvImport.openBadge')"
                :color="valueMapping[df.fieldKey]?.[rv.value] ? 'success' : 'warning'"
                density="compact"
              />
            </td>
          </tr>
        </OnyxTable>
      </div>

      <div class="csv-wiz__save-tpl">
        <OnyxInput v-model="templateName" :label="t('csvImport.templateName')" placeholder="e.g. LeanIX Capability Export" />
        <OnyxButton :label="t('csvImport.saveTemplate')" mode="outline" @click="handleSaveTemplate" />
      </div>

      <div class="csv-wiz__nav">
        <OnyxButton :label="t('csvImport.back')" mode="outline" @click="step = 2" />
        <OnyxButton :label="t('csvImport.nextToValidate')" :loading="busy" @click="goToPhase4" />
      </div>
    </OnyxCard>

    <!-- PHASE 4: Dry-Run & Import -->
    <OnyxCard v-if="step === 4 && report" class="csv-wiz__card">
      <OnyxHeadline is="h2">
        4. {{ report.dry_run ? t("csvImport.dryRunTitle") : t("csvImport.resultTitle") }}
      </OnyxHeadline>

      <div class="csv-wiz__kpis">
        <OnyxTag :label="`${t('csvImport.created')}: ${report.created}`" color="success" />
        <OnyxTag :label="`${t('csvImport.updated')}: ${report.updated}`" color="info" />
        <OnyxTag :label="`${t('csvImport.skipped')}: ${report.skipped}`" color="neutral" />
        <OnyxTag :label="`${t('csvImport.failed')}: ${report.failed}`" :color="report.failed > 0 ? 'danger' : 'neutral'" />
      </div>

      <OnyxTable v-if="report.issues.length > 0" striped>
        <template #head>
          <tr>
            <th>Row</th>
            <th>Error</th>
          </tr>
        </template>
        <tr v-for="(iss, idx) in report.issues" :key="idx">
          <td><strong>#{{ iss.row }}</strong></td>
          <td>{{ iss.message }}</td>
        </tr>
      </OnyxTable>

      <div class="csv-wiz__nav">
        <OnyxButton :label="t('csvImport.back')" mode="outline" @click="step = 3" />
        <OnyxButton
          v-if="report.issues.length > 0"
          :label="t('csvImport.downloadErrors')"
          mode="outline"
          color="danger"
          @click="downloadErrorCsv"
        />
        <OnyxButton
          v-if="report.dry_run"
          :label="t('csvImport.executeAction')"
          :loading="busy"
          @click="handleExecuteImport"
        />
        <OnyxButton
          v-else
          :label="t('csvImport.newImport')"
          mode="outline"
          @click="step = 1; parsed = null; report = null"
        />
      </div>
    </OnyxCard>
  </div>
</template>

<style scoped lang="scss">
.csv-wiz {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-md);

  &__steps {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }

  &__card {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-md);
  }

  &__grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
    gap: var(--onyx-spacing-md);
  }

  &__field {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-3xs);
    font-size: 0.875rem;
  }

  &__select {
    height: 2.25rem;
    padding: 0 var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &__upload-row {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-md);
  }

  &__upload-btn {
    display: inline-flex;
    align-items: center;
    height: 2.5rem;
    padding: 0 var(--onyx-spacing-md);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-base-primary-500);
    border-radius: var(--onyx-radius-sm);
    color: var(--onyx-color-base-primary-500);
    font-weight: 600;
    cursor: pointer;
  }

  &__val-group {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-xs);
  }

  &__val-header {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-sm);

    h3 {
      margin: 0;
    }
  }

  &__save-tpl {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--onyx-spacing-sm);
  }

  &__kpis {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-sm);
  }

  &__nav {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-sm);
    padding-top: var(--onyx-spacing-sm);
  }

  &__status {
    margin: 0;
    color: var(--onyx-color-text-icons-success-intense);
  }

  &__error {
    margin: 0;
    color: var(--onyx-color-text-icons-danger-intense);
  }
}
</style>
