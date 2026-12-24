<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HInput } from "@/components/ui";
import {
  apiClient,
  type AdvancedFilterDTO,
  type AttributeDefinitionDTO,
  type ElementTypeDTO,
  type FilterRuleDTO,
  type MetaType,
  type SavedFilterDTO,
  type UserSummaryDTO,
} from "@/api/client";
import { orgApi, type RefDTO } from "@/api/organization";
import { technologyApi, type TechProductDTO } from "@/api/technology";
import { TECH_LEVELS } from "@/utils/technology";
import { encodeFilter } from "@/utils/filterUrl";
import { useAuthStore } from "@/stores/auth";
import { confirmDelete } from "@/composables/confirmDelete";
import { LIFECYCLE_PHASES } from "@/utils/lifecycle";
import { formatDate } from "@/utils/format";

const props = defineProps<{
  scope: "inventory" | "capabilities";
  metaTypes: MetaType[];
  elementTypes: ElementTypeDTO[];
  attributeDefs: AttributeDefinitionDTO[];
  modelValue: AdvancedFilterDTO;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: AdvancedFilterDTO];
  apply: [];
}>();

const { t, locale } = useI18n();
const authStore = useAuthStore();
const route = useRoute();
const router = useRouter();

const expanded = ref(false);
/** Conditions in the builder; they only become the active filter with "apply". */
const draft = ref<AdvancedFilterDTO>({ combinator: "AND", rules: [] });
const savedFilters = ref<SavedFilterDTO[]>([]);
const selectedPresetId = ref("");
const showSaveForm = ref(false);
const saveName = ref("");
const saveShared = ref(false);
const statusMessage = ref("");
const filterUsers = ref<UserSummaryDTO[]>([]);
const filterTeams = ref<RefDTO[]>([]);
const filterProducts = ref<TechProductDTO[]>([]);

const VERSION_OPERATORS: Record<string, string> = {
  eq: "=",
  neq: "≠",
  prefix: "Prefix",
  lt: "<",
  lte: "≤",
  gt: ">",
  gte: "≥",
};

interface FieldDescriptor {
  id: string;
  label: string;
  group: "fixed" | "attribute" | "bom";
  kind: "select" | "text" | "number" | "date" | "checkbox" | "tags" | "bom_package";
  options?: { value: string; label: string }[];
}

const allFields = computed<FieldDescriptor[]>(() => {
  const fixed: FieldDescriptor[] = [
    {
      id: "type",
      label: t("inventory.colType"),
      group: "fixed",
      kind: "select",
      options: props.metaTypes.map((mt) => ({ value: mt.key, label: mt.label })),
    },
    {
      id: "element_type_id",
      label: t("admin.tabElementTypes"),
      group: "fixed",
      kind: "select",
      options: props.elementTypes.map((et) => ({
        value: et.id,
        label: `${et.meta_type_key} → ${et.label}`,
      })),
    },
    {
      id: "lifecycle_phase",
      label: t("inventory.colLifecycle"),
      group: "fixed",
      kind: "select",
      options: LIFECYCLE_PHASES.map((p) => ({ value: p, label: t(`lifecycle.${p}`) })),
    },
    { id: "name", label: t("inventory.colName"), group: "fixed", kind: "text" },
    { id: "description", label: t("inventory.colDescription"), group: "fixed", kind: "text" },
    {
      id: "owner_user_id",
      label: t("inventory.colOwner"),
      group: "fixed",
      kind: "select",
      options: filterUsers.value.map((u) => ({
        value: u.id,
        label: `${u.display_name} (${u.email})`,
      })),
    },
    {
      id: "owner_team_id",
      label: t("inventory.colOwnerTeam"),
      group: "fixed",
      kind: "select",
      options: filterTeams.value.map((team) => ({ value: team.id, label: team.name })),
    },
    {
      id: "quality_seal_status",
      label: t("inventory.colQualitySeal"),
      group: "fixed",
      kind: "select",
      options: [
        { value: "valid", label: t("detail.qualitySealValid") },
        { value: "broken", label: t("detail.qualitySealBroken") },
        { value: "unverified", label: t("detail.qualitySealUnverified") },
      ],
    },
    {
      id: "quality_seal_expires_at",
      label: `${t("inventory.colQualitySeal")} (${t("detail.qualitySealExpiresAt")})`,
      group: "fixed",
      kind: "date",
    },
    {
      id: "tech:risk",
      label: t("tech.risk"),
      group: "fixed",
      kind: "select",
      options: TECH_LEVELS.map((level) => ({ value: level, label: t(`tech.level.${level}`) })),
    },
    {
      id: "tech:product",
      label: t("tech.product"),
      group: "fixed",
      kind: "select",
      options: filterProducts.value.map((p) => ({ value: p.id, label: p.name })),
    },
    { id: "tech:support_ends_before", label: t("tech.supportEnd"), group: "fixed", kind: "date" },
    { id: "tags", label: "Tags", group: "fixed", kind: "tags" },
  ];

  const custom: FieldDescriptor[] = props.attributeDefs.map((def) => {
    let kind: FieldDescriptor["kind"] = "text";
    if (def.field_type === "select" || def.field_type === "radio") kind = "select";
    else if (def.field_type === "multiselect") kind = "tags";
    else if (def.field_type === "checkbox") kind = "checkbox";
    else if (def.field_type === "number") kind = "number";
    else if (def.field_type === "date") kind = "date";

    return {
      id: `attr:${def.key}`,
      label: def.label,
      group: "attribute",
      kind,
      options: def.options.map((o) => ({ value: o.value, label: o.label })),
    };
  });

  const bom: FieldDescriptor[] = [
    { id: "bom:package", label: t("bom.filterPackageVersion"), group: "bom", kind: "bom_package" },
    { id: "bom:name", label: t("bom.filterName"), group: "bom", kind: "text" },
    { id: "bom:vendor", label: t("bom.filterVendor"), group: "bom", kind: "text" },
    { id: "bom:license", label: t("bom.filterLicense"), group: "bom", kind: "text" },
  ];

  return [...fixed, ...custom, ...bom];
});

function fieldById(id: string): FieldDescriptor | undefined {
  return allFields.value.find((f) => f.id === id);
}

function operatorsForField(fieldId: string): { value: string; label: string }[] {
  const f = fieldById(fieldId);
  const kind = f?.kind ?? "text";
  if (fieldId === "tech:support_ends_before") {
    return [{ value: "lt", label: "<" }];
  }
  if (kind === "bom_package") {
    return [{ value: "eq", label: t("bom.usesPackage") }];
  }
  if (kind === "checkbox") {
    return [{ value: "eq", label: "=" }];
  }
  if (kind === "select") {
    return [
      { value: "eq", label: "=" },
      { value: "neq", label: "≠" },
      { value: "in", label: "∈ (in)" },
      { value: "not_in", label: "∉ (not in)" },
      { value: "is_empty", label: t("filters.opEmpty") },
      { value: "is_not_empty", label: t("filters.opNotEmpty") },
    ];
  }
  if (kind === "number" || kind === "date") {
    return [
      { value: "eq", label: "=" },
      { value: "neq", label: "≠" },
      { value: "gt", label: ">" },
      { value: "gte", label: "≥" },
      { value: "lt", label: "<" },
      { value: "lte", label: "≤" },
      { value: "is_empty", label: t("filters.opEmpty") },
      { value: "is_not_empty", label: t("filters.opNotEmpty") },
    ];
  }
  return [
    { value: "contains", label: t("filters.opContains") },
    { value: "not_contains", label: t("filters.opNotContains") },
    { value: "eq", label: "=" },
    { value: "neq", label: "≠" },
    { value: "is_empty", label: t("filters.opEmpty") },
    { value: "is_not_empty", label: t("filters.opNotEmpty") },
  ];
}

function syncToUrl(next: AdvancedFilterDTO) {
  const query = { ...route.query };
  if (next.rules.length > 0) {
    try {
      query.filter = encodeFilter(next);
    } catch {
      // ignore encoding error
    }
  } else {
    delete query.filter;
  }
  void router.replace({ query });
}

watch(
  () => props.modelValue,
  (applied) => {
    draft.value = { combinator: applied.combinator, rules: [...applied.rules] };
  },
  { immediate: true },
);

const hasPendingChanges = computed(() => JSON.stringify(draft.value) !== JSON.stringify(props.modelValue));

function applyFilter(next: AdvancedFilterDTO) {
  emit("update:modelValue", next);
  syncToUrl(next);
  emit("apply");
}

function applyDraft() {
  applyFilter({ combinator: draft.value.combinator, rules: [...draft.value.rules] });
}

function toggleBuilder() {
  expanded.value = !expanded.value;
  if (expanded.value && draft.value.rules.length === 0) addRule();
}

function closeBuilder() {
  expanded.value = false;
  draft.value = { combinator: props.modelValue.combinator, rules: [...props.modelValue.rules] };
}

function addRule() {
  const field = props.attributeDefs[0] ? `attr:${props.attributeDefs[0].key}` : "type";
  const descriptor = fieldById(field);
  draft.value.rules.push({
    field,
    operator: operatorsForField(field)[0]?.value ?? "eq",
    value: descriptor?.kind === "checkbox" ? true : (descriptor?.options?.[0]?.value ?? ""),
  });
}

function updateRule(idx: number, patch: Partial<FilterRuleDTO>) {
  draft.value.rules = draft.value.rules.map((r, i) => {
    if (i !== idx) return r;
    const updated = { ...r, ...patch };
    if (patch.field) {
      const ops = operatorsForField(patch.field);
      updated.operator = ops[0]?.value ?? "eq";
      const f = fieldById(patch.field);
      updated.value =
        f?.kind === "bom_package"
          ? { name: "", version_op: "eq", version: "", vendor: "" }
          : f?.kind === "checkbox"
            ? true
            : f?.options?.[0]?.value ?? "";
    }
    return updated;
  });
}

function removeDraftRule(idx: number) {
  draft.value.rules = draft.value.rules.filter((_, i) => i !== idx);
}

function removeActiveRule(idx: number) {
  applyFilter({
    combinator: props.modelValue.combinator,
    rules: props.modelValue.rules.filter((_, i) => i !== idx),
  });
}

function clearAll() {
  selectedPresetId.value = "";
  showSaveForm.value = false;
  applyFilter({ combinator: "AND", rules: [] });
}

function bomPackageObj(val: unknown): { name: string; version_op: string; version: string; vendor: string } {
  const obj = (typeof val === "object" && val !== null ? val : {}) as Record<string, unknown>;
  return {
    name: String(obj.name ?? ""),
    version_op: String(obj.version_op ?? "eq"),
    version: String(obj.version ?? ""),
    vendor: String(obj.vendor ?? ""),
  };
}

function updateBomPackage(idx: number, patch: Partial<{ name: string; version_op: string; version: string; vendor: string }>) {
  const current = bomPackageObj(draft.value.rules[idx]?.value);
  updateRule(idx, { value: { ...current, ...patch } });
}

function ruleValueLabel(rule: FilterRuleDTO, field: FieldDescriptor | undefined): string {
  if (typeof rule.value === "boolean") return rule.value ? t("filters.yes") : t("filters.no");
  const values = Array.isArray(rule.value) ? rule.value : [rule.value ?? ""];
  if (field?.kind === "date") return formatDate(String(values[0]), locale.value);
  return values
    .map((value) => field?.options?.find((o) => o.value === value)?.label ?? (rule.field === "owner_user_id" && filterUsers.value.length > 0 ? t("filters.unknownUser") : String(value)))
    .join(", ");
}

function chipLabel(rule: FilterRuleDTO): string {
  if (rule.field === "bom:package") {
    const pkg = bomPackageObj(rule.value);
    const parts = [pkg.name || "*"];
    if (pkg.version) parts.push(`${VERSION_OPERATORS[pkg.version_op] ?? pkg.version_op} ${pkg.version}`);
    if (pkg.vendor) parts.push(`(${pkg.vendor})`);
    return `BOM: ${parts.join(" ")}`;
  }
  const f = fieldById(rule.field);
  const name = f?.label ?? rule.field;
  if (rule.operator === "is_empty") return `${name} ${t("filters.opEmpty")}`;
  if (rule.operator === "is_not_empty") return `${name} ${t("filters.opNotEmpty")}`;
  const operator = operatorsForField(rule.field).find((op) => op.value === rule.operator)?.label ?? rule.operator;
  return `${name} ${operator} ${ruleValueLabel(rule, f)}`;
}

async function loadSavedFilters() {
  if (!authStore.accessToken) return;
  try {
    const res = await apiClient.listSavedFilters(authStore.accessToken, props.scope);
    savedFilters.value = res.items;
  } catch {
    // non-fatal
  }
}

function applyPreset() {
  const found = savedFilters.value.find((f) => f.id === selectedPresetId.value);
  if (!found) return;
  applyFilter(found.filter);
}

async function handleSavePreset() {
  if (!authStore.accessToken || !saveName.value.trim()) return;
  try {
    const saved = await apiClient.saveFilter(authStore.accessToken, {
      name: saveName.value.trim(),
      scope: props.scope,
      is_shared: saveShared.value,
      filter: props.modelValue,
    });
    saveName.value = "";
    saveShared.value = false;
    showSaveForm.value = false;
    selectedPresetId.value = saved.id;
    statusMessage.value = t("filters.savedNotice");
    await loadSavedFilters();
  } catch {
    // ignore
  }
}

async function handleDeletePreset() {
  if (!authStore.accessToken || !selectedPresetId.value) return;
  if (!(await confirmDelete(savedFilters.value.find((f) => f.id === selectedPresetId.value)?.name))) return;
  try {
    await apiClient.deleteSavedFilter(authStore.accessToken, selectedPresetId.value);
    selectedPresetId.value = "";
    await loadSavedFilters();
  } catch {
    // ignore
  }
}

onMounted(() => {
  // Restore filter from URL ?filter=... if present
  const raw = route.query.filter;
  if (typeof raw === "string" && raw) {
    try {
      const parsed = JSON.parse(decodeURIComponent(escape(atob(raw)))) as AdvancedFilterDTO;
      if (parsed && Array.isArray(parsed.rules)) {
        emit("update:modelValue", {
          combinator: parsed.combinator === "OR" ? "OR" : "AND",
          rules: parsed.rules,
        });
        emit("apply");
      }
    } catch {
      // ignore invalid url param
    }
  }
  void loadSavedFilters();
  if (authStore.accessToken) {
    void apiClient.listUsers(authStore.accessToken, undefined, 200).then((res) => {
      filterUsers.value = res.items ?? [];
    }).catch(() => {});
    void technologyApi.list(authStore.accessToken, { limit: 200 }).then((res) => {
      filterProducts.value = res.items.map((item) => item.product).sort((a, b) => a.name.localeCompare(b.name));
    }).catch(() => {});
    void orgApi.listTeams(authStore.accessToken).then((res) => {
      filterTeams.value = res.items;
    }).catch(() => {});
  }
});
</script>

<template>
  <div class="adv-filter">
    <!-- Top bar: host controls (search/type), filter toggle, saved presets -->
    <div class="pc-toolbar adv-filter__bar">
      <slot name="leading" />

      <button
        type="button"
        class="adv-filter__toggle"
        :class="{ 'is-active': expanded || modelValue.rules.length > 0 }"
        :aria-expanded="expanded"
        @click="toggleBuilder"
      >
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3" />
        </svg>
        <span>{{ t("filters.filterButton") }}</span>
        <span v-if="modelValue.rules.length > 0" class="adv-filter__count">{{ modelValue.rules.length }}</span>
      </button>

      <select
        v-if="savedFilters.length > 0"
        v-model="selectedPresetId"
        class="adv-filter__preset"
        :aria-label="t('filters.savedPresets')"
        @change="applyPreset"
      >
        <option value="">{{ t("filters.savedPresets") }}</option>
        <option v-for="sf in savedFilters" :key="sf.id" :value="sf.id">
          {{ sf.name }}{{ sf.is_shared ? ` (${t("filters.team")})` : "" }}
        </option>
      </select>

      <HIconButton
        v-if="selectedPresetId"
        :icon="iconTrash"
        :label="t('filters.deletePreset')"
        tone="danger"
        @click="handleDeletePreset"
      />

      <slot name="trailing" />
    </div>

    <!-- Active Filter Chips -->
    <div v-if="modelValue.rules.length > 0" class="pc-chips adv-filter__chips">
      <span class="pc-badge">{{ modelValue.combinator === "AND" ? t("filters.matchAll") : t("filters.matchAny") }}</span>
      <span v-for="(rule, idx) in modelValue.rules" :key="idx" class="pc-chip adv-filter__chip">
        {{ chipLabel(rule) }}
        <button
          type="button"
          class="adv-filter__chip-x"
          :aria-label="t('filters.removeRule')"
          :title="t('filters.removeRule')"
          @click="removeActiveRule(idx)"
        >
          ×
        </button>
      </span>
      <button type="button" class="adv-filter__link" @click="showSaveForm = !showSaveForm">
        {{ t("filters.savePreset") }}
      </button>
      <button type="button" class="adv-filter__link adv-filter__link--danger" @click="clearAll">
        {{ t("filters.resetAll") }}
      </button>
    </div>

    <!-- Save Preset Inline Form -->
    <form v-if="showSaveForm" class="pc-section pc-section--tinted adv-filter__save-form" @submit.prevent="handleSavePreset">
      <HInput v-model="saveName" :label="t('filters.presetName')" required />
      <label class="pc-check">
        <input v-model="saveShared" type="checkbox" />
        <span>{{ t("filters.shareWithTeam") }}</span>
      </label>
      <HButton :label="t('admin.save')" type="submit" />
    </form>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok">{{ statusMessage }}</p>

    <!-- Visual Rule Builder -->
    <div v-if="expanded" class="pc-section pc-section--tinted adv-filter__builder">
      <div class="adv-filter__comb">
        <span>{{ t("filters.combinatorLabel") }}</span>
        <select
          v-model="draft.combinator"
          class="pc-input--sm"
        >
          <option value="AND">{{ t("filters.combineAnd") }}</option>
          <option value="OR">{{ t("filters.combineOr") }}</option>
        </select>
      </div>

      <div v-for="(rule, idx) in draft.rules" :key="idx" class="adv-filter__rule">
        <!-- Field selector -->
        <select
          :value="rule.field"
          @change="updateRule(idx, { field: ($event.target as HTMLSelectElement).value })"
        >
          <optgroup :label="t('filters.fixedFields')">
            <option v-for="f in allFields.filter((x) => x.group === 'fixed')" :key="f.id" :value="f.id">
              {{ f.label }}
            </option>
          </optgroup>
          <optgroup :label="t('filters.customAttributes')">
            <option v-for="f in allFields.filter((x) => x.group === 'attribute')" :key="f.id" :value="f.id">
              {{ f.label }}
            </option>
          </optgroup>
          <optgroup :label="t('bom.tabTitle')">
            <option v-for="f in allFields.filter((x) => x.group === 'bom')" :key="f.id" :value="f.id">
              {{ f.label }}
            </option>
          </optgroup>
        </select>

        <!-- Operator selector -->
        <select
          :value="rule.operator"
          @change="updateRule(idx, { operator: ($event.target as HTMLSelectElement).value })"
        >
          <option v-for="op in operatorsForField(rule.field)" :key="op.value" :value="op.value">
            {{ op.label }}
          </option>
        </select>

        <!-- Value control -->
        <template v-if="rule.operator !== 'is_empty' && rule.operator !== 'is_not_empty'">
          <!-- Correlated BOM Package + SemVer Version -->
          <div v-if="fieldById(rule.field)?.kind === 'bom_package'" class="adv-filter__bom-inputs">
            <input
              type="text"
              :value="bomPackageObj(rule.value).name"
              :placeholder="t('bom.colName')"
              @input="updateBomPackage(idx, { name: ($event.target as HTMLInputElement).value })"
            />
            <select
              :value="bomPackageObj(rule.value).version_op"
              @change="updateBomPackage(idx, { version_op: ($event.target as HTMLSelectElement).value })"
            >
              <option v-for="(symbol, op) in VERSION_OPERATORS" :key="op" :value="op">{{ symbol }}</option>
            </select>
            <input
              type="text"
              :value="bomPackageObj(rule.value).version"
              placeholder="1.5.19"
              @input="updateBomPackage(idx, { version: ($event.target as HTMLInputElement).value })"
            />
            <input
              type="text"
              :value="bomPackageObj(rule.value).vendor"
              :placeholder="t('bom.colVendor')"
              @input="updateBomPackage(idx, { vendor: ($event.target as HTMLInputElement).value })"
            />
          </div>

          <!-- Checkbox boolean -->
          <select
            v-else-if="fieldById(rule.field)?.kind === 'checkbox'"
            :value="String(Boolean(rule.value))"
            @change="updateRule(idx, { value: ($event.target as HTMLSelectElement).value === 'true' })"
          >
            <option value="true">{{ t("filters.yes") }}</option>
            <option value="false">{{ t("filters.no") }}</option>
          </select>

          <!-- Select single -->
          <select
            v-else-if="
              fieldById(rule.field)?.kind === 'select' &&
              rule.operator !== 'in' &&
              rule.operator !== 'not_in'
            "
            :value="String(rule.value ?? '')"
            @change="updateRule(idx, { value: ($event.target as HTMLSelectElement).value })"
          >
            <option value="">—</option>
            <option v-for="opt in fieldById(rule.field)?.options ?? []" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </option>
          </select>

          <!-- Multi-value (in / not_in) -->
          <input
            v-else-if="rule.operator === 'in' || rule.operator === 'not_in'"
            type="text"
            :value="Array.isArray(rule.value) ? rule.value.join(', ') : String(rule.value ?? '')"
            placeholder="Cloud, SaaS"
            @input="
              updateRule(idx, {
                value: ($event.target as HTMLInputElement).value
                  .split(',')
                  .map((s) => s.trim())
                  .filter(Boolean),
              })
            "
          />

          <!-- Number / Date / Text -->
          <input
            v-else
            :type="
              fieldById(rule.field)?.kind === 'number'
                ? 'number'
                : fieldById(rule.field)?.kind === 'date'
                  ? 'date'
                  : 'text'
            "
            :value="String(rule.value ?? '')"
            @input="updateRule(idx, { value: ($event.target as HTMLInputElement).value })"
          />
        </template>

        <HIconButton
          :icon="iconTrash"
          :label="t('filters.removeRule')"
          tone="danger"
          @click="removeDraftRule(idx)"
        />
      </div>

      <div class="adv-filter__footer">
        <HButton :label="t('filters.addRule')" variant="secondary" size="sm" @click="addRule" />
        <span class="pc-toolbar__spacer" />
        <HButton :label="t('filters.close')" variant="ghost" size="sm" @click="closeBuilder" />
        <HButton :label="t('filters.applyAction')" size="sm" :disabled="!hasPendingChanges" @click="applyDraft" />
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.adv-filter {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;

  &__toggle {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-height: var(--pc-control-h);
    padding: 0.4rem 0.8rem;
    border-radius: var(--pc-radius);
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--foreground);
    font: inherit;
    font-size: 0.875rem;
    font-weight: 500;
    cursor: pointer;
    transition: background-color 0.15s, border-color 0.15s, color 0.15s;

    svg {
      color: var(--muted);
    }

    &:hover {
      background: var(--hover);
    }

    &.is-active {
      border-color: color-mix(in srgb, var(--accent-strong) 55%, transparent);
      background: var(--accent-soft);
      color: var(--accent-text);

      svg {
        color: currentColor;
      }
    }

    &:focus-visible {
      outline: none;
      box-shadow: var(--focus-ring);
    }
  }

  &__count {
    min-width: 1.15rem;
    padding: 0 0.35rem;
    border-radius: 999px;
    background: var(--accent);
    color: var(--accent-fg);
    font-size: 0.7rem;
    font-weight: 700;
    line-height: 1.15rem;
    text-align: center;
  }

  &__preset {
    max-width: 14rem;
  }

  &__chip {
    padding-right: 0.25rem;
    cursor: default;
  }

  &__chip-x {
    width: 24px;
    height: 24px;
    padding: 0;
    border: none;
    border-radius: 999px;
    background: none;
    color: var(--muted);
    font-size: 0.95rem;
    line-height: 1;
    cursor: pointer;

    &:hover {
      background: var(--neg-soft);
      color: var(--neg-text);
    }
  }

  &__link {
    border: none;
    background: none;
    padding: 0.2rem 0.35rem;
    color: var(--accent-text);
    font: inherit;
    font-size: 0.8rem;
    font-weight: 500;
    cursor: pointer;
    border-radius: 6px;

    &:hover {
      background: var(--hover);
    }

    &--danger {
      color: var(--muted);

      &:hover {
        color: var(--neg-text);
        background: var(--neg-soft);
      }
    }
  }

  &__comb {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    font-size: 0.8rem;
    font-weight: 500;
    color: var(--muted);
  }

  &__rule {
    display: grid;
    grid-template-columns: minmax(11rem, 1fr) minmax(8rem, 0.7fr) minmax(11rem, 1.5fr) auto;
    gap: 0.5rem;
    align-items: center;

    :deep(select),
    :deep(input) {
      width: 100%;
    }
  }

  &__bom-inputs {
    display: grid;
    grid-template-columns: 1.2fr 0.6fr 0.9fr 1fr;
    gap: 0.4rem;
  }

  &__footer {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding-top: 0.75rem;
    border-top: 1px solid var(--border);
  }

  &__save-form {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 0.9rem;
  }
}

@media (max-width: 860px) {
  .adv-filter__rule {
    grid-template-columns: 1fr;
  }
}
</style>
