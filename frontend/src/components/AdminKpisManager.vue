<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { iconTarget, iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HTable, HTag } from "@/components/ui";
import {
  apiClient,
  type ComponentDTO,
  type KPICalculationType,
  type KPIDefinitionDTO,
  type KPIDirection,
  type KPIScopeType,
  type KPITargetDTO,
} from "@/api/client";
import { formatDate } from "@/utils/format";
import { useAuthStore } from "@/stores/auth";
import { confirmDelete } from "@/composables/confirmDelete";
import { vModalEscape } from "@/composables/vModalEscape";

const { t, locale } = useI18n();

const CATEGORIES = ["strategy", "lifecycle", "portfolio", "governance", "arm", "custom"];
function categoryLabel(category: string): string {
  return CATEGORIES.includes(category) ? t(`kpi.topics.${category}`) : category;
}
const authStore = useAuthStore();

const dialog = ref<"" | "target" | "kpi">("");
function openTargetDialog(kpiId?: string) {
  if (kpiId) selectedKpiId.value = kpiId;
  errorMsg.value = "";
  dialog.value = "target";
}

function openKpiDialog() {
  errorMsg.value = "";
  dialog.value = "kpi";
}

const kpis = ref<KPIDefinitionDTO[]>([]);
const domains = ref<ComponentDTO[]>([]);
const capabilities = ref<ComponentDTO[]>([]);
const teams = ref<ComponentDTO[]>([]);
const statusMsg = ref("");
const errorMsg = ref("");

// Target upsert form
const selectedKpiId = ref("");
const targetScopeType = ref<KPIScopeType>("global");
const targetScopeId = ref("");
const targetValue = ref("80");
const warningThreshold = ref("65");
const criticalThreshold = ref("");
const targetDate = ref("");

// New KPI form
const newKey = ref("");
const newName = ref("");
const newDesc = ref("");
const newCategory = ref("strategy");
const newCalcType = ref<KPICalculationType>("ratio_pct");
const newUnit = ref("percent");
const newDirection = ref<KPIDirection>("higher_is_better");
const newBaseField = ref("type");
const newBaseOperator = ref("eq");
const newBaseValue = ref("Application");
const newMatchField = ref("attr:hosting_model");
const newMatchOperator = ref("eq");
const newMatchValue = ref("Cloud");
const newDefaultTarget = ref("80");
const newDefaultWarning = ref("65");

function scopeOptionsFor(st: KPIScopeType): ComponentDTO[] {
  if (st === "domain") return domains.value;
  if (st === "capability") return capabilities.value;
  if (st === "team") return teams.value;
  return [];
}

function scopeEntityName(st: KPIScopeType, id?: string | null): string {
  if (st === "global" || !id) return t("kpi.scopes.global");
  const found = scopeOptionsFor(st).find((c) => c.id === id);
  const label = t(`kpi.scopes.${st}`);
  return found ? `${label}: ${found.name}` : `${label}: ${id}`;
}

async function loadAll() {
  if (!authStore.accessToken) return;
  try {
    const [kpiRes, domRes, capRes, teamRes] = await Promise.all([
      apiClient.listKPIs(authStore.accessToken, true),
      apiClient.listComponents(authStore.accessToken, { type: "Domain", limit: 200 }),
      apiClient.listComponents(authStore.accessToken, { type: "Capability", limit: 200 }),
      apiClient.listComponents(authStore.accessToken, { type: "Team", limit: 200 }),
    ]);
    kpis.value = kpiRes.items;
    domains.value = domRes.items;
    capabilities.value = capRes.items;
    teams.value = teamRes.items;
    if (!selectedKpiId.value && kpiRes.items.length > 0) {
      selectedKpiId.value = kpiRes.items[0].id;
    }
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("kpiAdmin.errors.load");
  }
}

async function saveTarget() {
  if (!authStore.accessToken || !selectedKpiId.value) return;
  statusMsg.value = "";
  errorMsg.value = "";
  try {
    await apiClient.upsertKPITarget(authStore.accessToken, selectedKpiId.value, {
      scope_type: targetScopeType.value,
      scope_id: targetScopeType.value === "global" ? null : targetScopeId.value || null,
      target_value: Number(targetValue.value),
      warning_threshold: Number(warningThreshold.value),
      critical_threshold: String(criticalThreshold.value).trim() ? Number(criticalThreshold.value) : null,
      target_date: targetDate.value.trim() || null,
    });
    statusMsg.value = t("kpiAdmin.targetSaved");
    dialog.value = "";
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("kpiAdmin.errors.save");
  }
}

async function removeTarget(kpi: KPIDefinitionDTO, target: KPITargetDTO) {
  if (!authStore.accessToken || !target.id) return;
  if (!(await confirmDelete(`${kpi.name} · ${scopeEntityName(target.scope_type, target.scope_id)}`))) return;
  statusMsg.value = "";
  errorMsg.value = "";
  try {
    await apiClient.deleteKPITarget(authStore.accessToken, kpi.id, target.id);
    statusMsg.value = t("kpiAdmin.targetRemoved");
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("kpiAdmin.errors.delete");
  }
}

async function createCustomKPI() {
  if (!authStore.accessToken) return;
  statusMsg.value = "";
  errorMsg.value = "";
  try {
    const parseVal = (raw: string): unknown => {
      if (raw === "true") return true;
      if (raw === "false") return false;
      const num = Number(raw);
      if (raw.trim() !== "" && !Number.isNaN(num)) return num;
      return raw;
    };

    await apiClient.createKPI(authStore.accessToken, {
      key: newKey.value.trim(),
      name: newName.value.trim(),
      description: newDesc.value.trim(),
      category: newCategory.value,
      calculation_type: newCalcType.value,
      unit: newUnit.value,
      direction: newDirection.value,
      base_filter: {
        combinator: "AND",
        rules: [{ field: newBaseField.value.trim(), operator: newBaseOperator.value as any, value: parseVal(newBaseValue.value) }],
      },
      matching_filter:
        newCalcType.value === "ratio_pct"
          ? {
              combinator: "AND",
              rules: [{ field: newMatchField.value.trim(), operator: newMatchOperator.value as any, value: parseVal(newMatchValue.value) }],
            }
          : null,
      targets: [
        {
          scope_type: "global",
          target_value: Number(newDefaultTarget.value),
          warning_threshold: Number(newDefaultWarning.value),
        },
      ],
    });
    newKey.value = "";
    newName.value = "";
    newDesc.value = "";
    statusMsg.value = t("kpiAdmin.created");
    dialog.value = "";
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("kpiAdmin.errors.save");
  }
}

async function removeKPI(kpi: KPIDefinitionDTO) {
  if (!authStore.accessToken) return;
  if (!(await confirmDelete(kpi.name))) return;
  statusMsg.value = "";
  errorMsg.value = "";
  try {
    await apiClient.deleteKPI(authStore.accessToken, kpi.id);
    statusMsg.value = t("kpiAdmin.deleted");
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("kpiAdmin.errors.delete");
  }
}

defineExpose({ openTargetDialog, openKpiDialog });

onMounted(loadAll);
</script>

<template>
  <div class="pc-page">
    <p v-if="statusMsg" class="pc-alert pc-alert--ok" role="status">{{ statusMsg }}</p>
    <p v-if="errorMsg && !dialog" class="pc-alert pc-alert--err" role="alert">{{ errorMsg }}</p>

    <HTable>
      <template #head>
        <tr>
          <th>{{ t("kpiAdmin.colKpi") }}</th>
          <th>{{ t("kpiAdmin.colCategory") }}</th>
          <th>{{ t("kpiAdmin.colFormula") }}</th>
          <th>{{ t("kpiAdmin.colTargets") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="k in kpis" :key="k.id">
        <td>
          <div class="kpi-admin__name">{{ k.name }}</div>
          <div class="pc-mono pc-muted kpi-admin__key">{{ k.key }}</div>
        </td>
        <td><HTag :label="categoryLabel(k.category)" color="info" /></td>
        <td>
          {{ k.calculation_type === "ratio_pct" ? t("kpiAdmin.calcRatio") : t("kpiAdmin.calcCount") }}
          <span class="pc-muted">· {{ k.direction === "higher_is_better" ? t("kpiAdmin.higherBetter") : t("kpiAdmin.lowerBetter") }}</span>
        </td>
        <td>
          <div v-for="tgt in k.targets ?? []" :key="tgt.id" class="kpi-admin__target">
            <span>
              <span class="kpi-admin__scope">{{ scopeEntityName(tgt.scope_type, tgt.scope_id) }}</span>
              {{ t("kpiAdmin.targetSummary", { target: `${tgt.target_value}${k.unit === "percent" ? "%" : ""}`, warn: `${tgt.warning_threshold}${k.unit === "percent" ? "%" : ""}` }) }}
              <span v-if="tgt.target_date" class="pc-muted"> · {{ formatDate(tgt.target_date, locale) }}</span>
            </span>
            <button
              v-if="tgt.scope_type !== 'global' && tgt.id"
              type="button"
              class="pc-icon-btn pc-icon-btn--ghost kpi-admin__remove"
              :aria-label="t('kpiAdmin.removeTarget')"
              :title="t('kpiAdmin.removeTarget')"
              @click="removeTarget(k, tgt)"
            >
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
            </button>
          </div>
        </td>
        <td class="pc-row-actions">
          <HIconButton :icon="iconTarget" :label="t('kpiAdmin.setTarget')" @click="openTargetDialog(k.id)" />
          <HIconButton v-if="authStore.isAdmin" :icon="iconTrash" :label="t('common.delete')" tone="danger" @click="removeKPI(k)" />
        </td>
      </tr>
    </HTable>

    <!-- Dialog: set / override target -->
    <div v-if="dialog === 'target'" class="pc-modal-backdrop" @click.self="dialog = ''">
      <form v-modal-escape="() => (dialog = '')" class="pc-modal" role="dialog" aria-modal="true" @submit.prevent="saveTarget">
        <div class="pc-modal__head">
          <h2 class="pc-modal__title">{{ t("kpiAdmin.setTargetTitle") }}</h2>
        </div>
        <label class="pc-field">
          <span>KPI</span>
          <select v-model="selectedKpiId" required>
            <option v-for="k in kpis" :key="k.id" :value="k.id">{{ k.name }}</option>
          </select>
        </label>
        <div class="pc-field-row">
          <label class="pc-field">
            <span>{{ t("kpi.scope") }}</span>
            <select v-model="targetScopeType">
              <option value="global">{{ t("kpiAdmin.scopeGlobalDefault") }}</option>
              <option value="domain">{{ t("kpi.scopes.domain") }}</option>
              <option value="capability">{{ t("kpi.scopes.capability") }}</option>
              <option value="team">{{ t("kpi.scopes.team") }}</option>
            </select>
          </label>
          <label v-if="targetScopeType !== 'global'" class="pc-field">
            <span>{{ t("kpi.scopeEntity") }}</span>
            <select v-model="targetScopeId" required>
              <option v-for="opt in scopeOptionsFor(targetScopeType)" :key="opt.id" :value="opt.id">{{ opt.name }}</option>
            </select>
          </label>
        </div>
        <div class="pc-field-row">
          <label class="pc-field">
            <span>{{ t("kpiAdmin.targetValue") }} *</span>
            <input v-model="targetValue" type="number" step="any" required />
          </label>
          <label class="pc-field">
            <span>{{ t("kpiAdmin.warningThreshold") }} *</span>
            <input v-model="warningThreshold" type="number" step="any" required />
          </label>
          <label class="pc-field">
            <span>{{ t("kpiAdmin.criticalThreshold") }}</span>
            <input v-model="criticalThreshold" type="number" step="any" />
          </label>
        </div>
        <label class="pc-field">
          <span>{{ t("kpiAdmin.targetDate") }}</span>
          <input v-model="targetDate" type="date" />
        </label>
        <p v-if="errorMsg" class="pc-alert pc-alert--err" role="alert">{{ errorMsg }}</p>
        <div class="pc-form-actions">
          <HButton :label="t('common.cancel')" variant="secondary" @click="dialog = ''" />
          <HButton :label="t('kpiAdmin.saveTarget')" type="submit" />
        </div>
      </form>
    </div>

    <!-- Dialog: new declarative KPI -->
    <div v-if="dialog === 'kpi'" class="pc-modal-backdrop" @click.self="dialog = ''">
      <form v-modal-escape="() => (dialog = '')" class="pc-modal pc-modal--wide" role="dialog" aria-modal="true" @submit.prevent="createCustomKPI">
        <div class="pc-modal__head">
          <h2 class="pc-modal__title">{{ t("kpiAdmin.newKpiTitle") }}</h2>
        </div>
        <div class="pc-field-row">
          <label class="pc-field">
            <span>{{ t("admin.colName") }} *</span>
            <input v-model="newName" type="text" required placeholder="Tier-1 Cloud Readiness" />
          </label>
          <label class="pc-field">
            <span>{{ t("admin.attrKey") }} *</span>
            <input v-model="newKey" type="text" required placeholder="cloud_tier1_pct" class="pc-mono" />
          </label>
        </div>
        <label class="pc-field">
          <span>{{ t("admin.colDescription") }}</span>
          <input v-model="newDesc" type="text" />
        </label>
        <div class="pc-field-row">
          <label class="pc-field">
            <span>{{ t("kpiAdmin.colCategory") }}</span>
            <select v-model="newCategory">
              <option v-for="c in CATEGORIES" :key="c" :value="c">{{ categoryLabel(c) }}</option>
            </select>
          </label>
          <label class="pc-field">
            <span>{{ t("kpiAdmin.calcType") }}</span>
            <select v-model="newCalcType">
              <option value="ratio_pct">{{ t("kpiAdmin.calcRatio") }}</option>
              <option value="count">{{ t("kpiAdmin.calcCount") }}</option>
            </select>
          </label>
          <label class="pc-field">
            <span>{{ t("kpiAdmin.direction") }}</span>
            <select v-model="newDirection">
              <option value="higher_is_better">{{ t("kpiAdmin.higherBetter") }}</option>
              <option value="lower_is_better">{{ t("kpiAdmin.lowerBetter") }}</option>
            </select>
          </label>
        </div>

        <fieldset class="kpi-admin__rule">
          <legend>{{ t("kpiAdmin.baseFilter") }}</legend>
          <div class="pc-field-row">
            <label class="pc-field">
              <span>{{ t("kpiAdmin.field") }}</span>
              <input v-model="newBaseField" type="text" placeholder="type" class="pc-mono" />
            </label>
            <label class="pc-field">
              <span>{{ t("kpiAdmin.value") }}</span>
              <input v-model="newBaseValue" type="text" placeholder="Application" />
            </label>
          </div>
        </fieldset>
        <fieldset v-if="newCalcType === 'ratio_pct'" class="kpi-admin__rule">
          <legend>{{ t("kpiAdmin.matchFilter") }}</legend>
          <div class="pc-field-row">
            <label class="pc-field">
              <span>{{ t("kpiAdmin.field") }}</span>
              <input v-model="newMatchField" type="text" placeholder="attr:hosting_model" class="pc-mono" />
            </label>
            <label class="pc-field">
              <span>{{ t("kpiAdmin.value") }}</span>
              <input v-model="newMatchValue" type="text" placeholder="Cloud" />
            </label>
          </div>
        </fieldset>

        <div class="pc-field-row">
          <label class="pc-field">
            <span>{{ t("kpiAdmin.defaultTarget") }}</span>
            <input v-model="newDefaultTarget" type="number" step="any" />
          </label>
          <label class="pc-field">
            <span>{{ t("kpiAdmin.defaultWarning") }}</span>
            <input v-model="newDefaultWarning" type="number" step="any" />
          </label>
        </div>
        <p v-if="errorMsg" class="pc-alert pc-alert--err" role="alert">{{ errorMsg }}</p>
        <div class="pc-form-actions">
          <HButton :label="t('common.cancel')" variant="secondary" @click="dialog = ''" />
          <HButton :label="t('kpiAdmin.createKpi')" type="submit" />
        </div>
      </form>
    </div>
  </div>
</template>

<style scoped lang="scss">
.kpi-admin__name {
  font-weight: 500;
}

.kpi-admin__key {
  font-size: 0.75rem;
}

.kpi-admin__target {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  font-size: 0.82rem;
  line-height: 1.6;
}

.kpi-admin__scope {
  font-weight: 500;
  margin-right: 0.25rem;
}

.kpi-admin__remove {
  width: 22px;
  height: 22px;
}

.kpi-admin__rule {
  margin: 0;
  padding: 0.75rem 0.9rem;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius);

  legend {
    padding: 0 0.3rem;
    font-size: 0.8rem;
    font-weight: 500;
    color: var(--muted);
  }
}
</style>
