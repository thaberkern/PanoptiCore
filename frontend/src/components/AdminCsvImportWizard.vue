<script setup lang="ts">
import { OnyxButton, OnyxTable, OnyxTag } from "sit-onyx";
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

const fileInput = ref<HTMLInputElement | null>(null);
const STEP_KEYS = ["phase1", "phase2", "phase3", "phase4"] as const;

function resetWizard() {
  step.value = 1;
  parsed.value = null;
  report.value = null;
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
    errorMessage.value = err instanceof Error ? err.message : t("csvImport.errors.parse");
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
    errorMessage.value = err instanceof Error ? err.message : t("csvImport.errors.values");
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
    errorMessage.value = err instanceof Error ? err.message : t("csvImport.errors.validate");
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
    errorMessage.value = err instanceof Error ? err.message : t("csvImport.errors.import");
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
    errorMessage.value = err instanceof Error ? err.message : t("csvImport.errors.template");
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
  <div class="pc-page">
    <ol class="csv-wiz__steps">
      <li
        v-for="(key, idx) in STEP_KEYS"
        :key="key"
        class="csv-wiz__step"
        :class="{ 'is-active': step === idx + 1, 'is-done': step > idx + 1 }"
        :aria-current="step === idx + 1 ? 'step' : undefined"
      >
        <span class="csv-wiz__step-num">{{ step > idx + 1 ? "✓" : idx + 1 }}</span>
        <span>{{ t(`csvImport.${key}`) }}</span>
      </li>
    </ol>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok" role="status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

    <!-- PHASE 1: Upload -->
    <section v-if="step === 1" class="pc-section">
      <h3 class="pc-section__title">1. {{ t("csvImport.phase1") }}</h3>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("csvImport.targetType") }}</span>
          <select v-model="metaTypeKey">
            <option v-for="mt in metaTypes" :key="mt.key" :value="mt.key">{{ mt.label }}</option>
          </select>
        </label>

        <label v-if="metaTypeKey === 'Capability'" class="pc-field">
          <span>{{ t("csvImport.hierarchyMode") }}</span>
          <select v-model="hierarchyMode">
            <option value="wide">{{ t("csvImport.modeWide") }}</option>
            <option value="parent_ref">{{ t("csvImport.modeParentRef") }}</option>
          </select>
        </label>

        <label class="pc-field">
          <span>{{ t("csvImport.duplicateStrategy") }}</span>
          <select v-model="duplicateStrategy">
            <option value="upsert">{{ t("csvImport.strategyUpsert") }}</option>
            <option value="skip">{{ t("csvImport.strategySkip") }}</option>
          </select>
        </label>

        <label v-if="templates.length > 0" class="pc-field">
          <span>{{ t("csvImport.loadTemplate") }}</span>
          <select v-model="selectedTemplateId" @change="applyTemplate">
            <option value="">—</option>
            <option v-for="tpl in templates" :key="tpl.id" :value="tpl.id">{{ tpl.name }} ({{ tpl.meta_type_key }})</option>
          </select>
        </label>
      </div>

      <div class="pc-toolbar">
        <OnyxButton :label="t('csvImport.selectFile')" mode="outline" @click="fileInput?.click()" />
        <input ref="fileInput" type="file" accept=".csv,text/csv" hidden @change="handleFileSelect" />
        <span v-if="parsed" class="pc-muted">
          <strong class="csv-wiz__file">{{ parsed.filename }}</strong>
          · {{ parsed.row_count }} {{ t("csvImport.rows") }} · {{ t("csvImport.delimiter") }} <code class="pc-mono">{{ parsed.delimiter }}</code>
        </span>
      </div>

      <OnyxTable v-if="parsed" class="csv-wiz__preview">
        <template #head>
          <tr>
            <th v-for="h in parsed.headers" :key="h">{{ h }}</th>
          </tr>
        </template>
        <tr v-for="(r, idx) in parsed.preview" :key="idx">
          <td v-for="(cell, cIdx) in r" :key="cIdx">{{ cell }}</td>
        </tr>
      </OnyxTable>

      <div class="pc-form-actions">
        <OnyxButton :label="t('csvImport.nextToColumns')" :disabled="!parsed" @click="step = 2" />
      </div>
    </section>

    <!-- PHASE 2: Column Mapping -->
    <section v-if="step === 2 && parsed" class="pc-section">
      <h3 class="pc-section__title">2. {{ t("csvImport.phase2") }}</h3>
      <OnyxTable>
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
            <select v-model="columnMapping[h]">
              <option value="">{{ t("csvImport.ignoreColumn") }}</option>
              <option v-for="opt in targetFieldOptions" :key="opt.key" :value="opt.key">
                {{ opt.label }}
              </option>
            </select>
          </td>
        </tr>
      </OnyxTable>

      <!-- Default fallback values for mandatory fields -->
      <div class="pc-field-row">
        <label v-if="applicableElementTypes.length > 0" class="pc-field">
          <span>{{ t("csvImport.defaultElementType") }}</span>
          <select v-model="defaultValues.element_type_id">
            <option value="">—</option>
            <option v-for="et in applicableElementTypes" :key="et.id" :value="et.id">{{ et.label }}</option>
          </select>
        </label>
        <label class="pc-field">
          <span>{{ t("csvImport.defaultLifecycle") }}</span>
          <select v-model="defaultValues.lifecycle_phase">
            <option value="Active">Active</option>
            <option value="Plan">Plan</option>
            <option value="PhaseIn">PhaseIn</option>
            <option value="PhaseOut">PhaseOut</option>
            <option value="EndOfLife">EndOfLife</option>
          </select>
        </label>
      </div>

      <div class="pc-form-actions">
        <OnyxButton :label="t('csvImport.back')" mode="outline" @click="step = 1" />
        <OnyxButton :label="t('csvImport.nextToValues')" :loading="busy" @click="goToPhase3" />
      </div>
    </section>

    <!-- PHASE 3: Value Mapping -->
    <section v-if="step === 3" class="pc-section">
      <h3 class="pc-section__title">3. {{ t("csvImport.phase3") }}</h3>
      <p v-if="discreteFieldsForPhase3.length === 0">{{ t("csvImport.noDiscreteFields") }}</p>

      <div v-for="df in discreteFieldsForPhase3" :key="df.fieldKey" class="csv-wiz__val-group">
        <div class="csv-wiz__val-header">
          <h4 class="csv-wiz__val-title">{{ df.label }}</h4>
          <OnyxTag
            :label="t('csvImport.progressMapped', { mapped: mappedCountForField(df), total: df.rawValues.length })"
            :color="mappedCountForField(df) === df.rawValues.length ? 'success' : 'warning'"
           
          />
        </div>
        <OnyxTable>
          <template #head>
            <tr>
              <th>{{ t("csvImport.csvRawValue") }}</th>
              <th>{{ t("csvImport.occurrences") }}</th>
              <th>{{ t("csvImport.mappedValue") }}</th>
              <th>{{ t("csvImport.status") }}</th>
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
               
              />
            </td>
          </tr>
        </OnyxTable>
      </div>

      <div class="csv-wiz__save-tpl">
        <label class="pc-field">
          <span>{{ t("csvImport.templateName") }}</span>
          <input v-model="templateName" type="text" placeholder="LeanIX Capability Export" />
        </label>
        <OnyxButton :label="t('csvImport.saveTemplate')" mode="outline" @click="handleSaveTemplate" />
      </div>

      <div class="pc-form-actions">
        <OnyxButton :label="t('csvImport.back')" mode="outline" @click="step = 2" />
        <OnyxButton :label="t('csvImport.nextToValidate')" :loading="busy" @click="goToPhase4" />
      </div>
    </section>

    <!-- PHASE 4: Dry-Run & Import -->
    <section v-if="step === 4 && report" class="pc-section">
      <h3 class="pc-section__title">
        4. {{ report.dry_run ? t("csvImport.dryRunTitle") : t("csvImport.resultTitle") }}
      </h3>

      <div class="csv-wiz__kpis">
        <OnyxTag :label="`${t('csvImport.created')}: ${report.created}`" color="success" />
        <OnyxTag :label="`${t('csvImport.updated')}: ${report.updated}`" color="info" />
        <OnyxTag :label="`${t('csvImport.skipped')}: ${report.skipped}`" color="neutral" />
        <OnyxTag :label="`${t('csvImport.failed')}: ${report.failed}`" :color="report.failed > 0 ? 'danger' : 'neutral'" />
      </div>

      <OnyxTable v-if="report.issues.length > 0" striped>
        <template #head>
          <tr>
            <th>{{ t("csvImport.row") }}</th>
            <th>{{ t("csvImport.error") }}</th>
          </tr>
        </template>
        <tr v-for="(iss, idx) in report.issues" :key="idx">
          <td><strong>#{{ iss.row }}</strong></td>
          <td>{{ iss.message }}</td>
        </tr>
      </OnyxTable>

      <div class="pc-form-actions">
        <OnyxButton :label="t('csvImport.back')" mode="outline" @click="step = 3" />
        <OnyxButton
          v-if="report.issues.length > 0"
          :label="t('csvImport.downloadErrors')"
          mode="outline"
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
          @click="resetWizard"
        />
      </div>
    </section>
  </div>
</template>

<style scoped lang="scss">
.csv-wiz__steps {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 1.5rem;
  margin: 0;
  padding: 0;
  list-style: none;
}

.csv-wiz__step {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.85rem;
  color: var(--muted);

  &.is-active {
    color: var(--foreground);
    font-weight: 600;
  }
}

.csv-wiz__step-num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.5rem;
  height: 1.5rem;
  border-radius: 50%;
  border: 1px solid var(--border-strong);
  font-size: 0.75rem;
  font-weight: 600;

  .is-active & {
    border-color: var(--accent);
    background: var(--accent);
    color: var(--accent-contrast, #04261c);
  }

  .is-done & {
    border-color: var(--accent);
    color: var(--accent-strong);
  }
}

.csv-wiz__file {
  color: var(--foreground);
}

.csv-wiz__preview {
  max-height: 22rem;
  overflow: auto;
}

.csv-wiz__val-group {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.csv-wiz__val-header {
  display: flex;
  align-items: center;
  gap: 0.6rem;
}

.csv-wiz__val-title {
  margin: 0;
  font-size: 0.9rem;
  font-weight: 600;
}

.csv-wiz__save-tpl {
  display: flex;
  align-items: flex-end;
  gap: 0.75rem;
  flex-wrap: wrap;

  .pc-field {
    flex: 1 1 18rem;
    max-width: 26rem;
  }
}

.csv-wiz__kpis {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}
</style>
