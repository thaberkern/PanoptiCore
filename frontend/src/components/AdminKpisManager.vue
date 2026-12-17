<script setup lang="ts">
import { iconTrash } from "@sit-onyx/icons";
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxIconButton, OnyxInput, OnyxTable, OnyxTag } from "sit-onyx";
import { onMounted, ref } from "vue";
import {
  apiClient,
  type ComponentDTO,
  type KPICalculationType,
  type KPIDefinitionDTO,
  type KPIDirection,
  type KPIScopeType,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const authStore = useAuthStore();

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
  if (st === "global" || !id) return "Global";
  const found = scopeOptionsFor(st).find((c) => c.id === id);
  return found ? `${st}: ${found.name}` : `${st}: ${id}`;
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
    errorMsg.value = err instanceof Error ? err.message : "Failed to load KPIs";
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
      critical_threshold: criticalThreshold.value.trim() ? Number(criticalThreshold.value) : null,
      target_date: targetDate.value.trim() || null,
    });
    statusMsg.value = "Target saved successfully.";
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to save target";
  }
}

async function removeTarget(kpiId: string, targetId: string) {
  if (!authStore.accessToken) return;
  statusMsg.value = "";
  errorMsg.value = "";
  try {
    await apiClient.deleteKPITarget(authStore.accessToken, kpiId, targetId);
    statusMsg.value = "Target removed.";
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to delete target";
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
    statusMsg.value = "KPI created.";
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to create KPI";
  }
}

async function removeKPI(id: string) {
  if (!authStore.accessToken) return;
  statusMsg.value = "";
  errorMsg.value = "";
  try {
    await apiClient.deleteKPI(authStore.accessToken, id);
    statusMsg.value = "KPI deleted.";
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to delete KPI";
  }
}

onMounted(loadAll);
</script>

<template>
  <div class="kpi-admin">
    <p v-if="statusMsg" class="kpi-admin__msg kpi-admin__msg--ok">{{ statusMsg }}</p>
    <p v-if="errorMsg" class="kpi-admin__msg kpi-admin__msg--err">{{ errorMsg }}</p>

    <OnyxTable striped>
      <template #head>
        <tr>
          <th>Key / Name</th>
          <th>Category</th>
          <th>Formula</th>
          <th>Targets (Global &amp; Scopes)</th>
          <th>Actions</th>
        </tr>
      </template>
      <tr v-for="k in kpis" :key="k.id">
        <td>
          <strong>{{ k.name }}</strong>
          <div class="kpi-admin__sub">{{ k.key }}</div>
        </td>
        <td><OnyxTag :label="k.category" color="info" /></td>
        <td>{{ k.calculation_type }} ({{ k.direction === "higher_is_better" ? "↑" : "↓" }})</td>
        <td>
          <div v-for="tgt in k.targets ?? []" :key="tgt.id" class="kpi-admin__target-row">
            <span>
              <strong>{{ scopeEntityName(tgt.scope_type, tgt.scope_id) }}:</strong>
              Target {{ tgt.target_value }}{{ k.unit === "percent" ? "%" : "" }}
              (Warn: {{ tgt.warning_threshold }}{{ k.unit === "percent" ? "%" : "" }})
              <span v-if="tgt.target_date"> · by {{ tgt.target_date }}</span>
            </span>
            <OnyxButton
              v-if="tgt.scope_type !== 'global' && tgt.id"
              label="×"
              mode="plain"
              density="compact"
              @click="removeTarget(k.id, tgt.id)"
            />
          </div>
        </td>
        <td>
          <OnyxIconButton :icon="iconTrash" label="Delete" color="danger" density="compact" @click="removeKPI(k.id)" />
        </td>
      </tr>
    </OnyxTable>

    <div class="kpi-admin__forms">
      <OnyxCard>
        <OnyxHeadline is="h3">Set / Override KPI Target Value</OnyxHeadline>
        <div class="kpi-admin__grid">
          <label class="kpi-admin__field">
            <span>KPI</span>
            <select v-model="selectedKpiId" class="kpi-admin__select">
              <option v-for="k in kpis" :key="k.id" :value="k.id">{{ k.name }} ({{ k.key }})</option>
            </select>
          </label>
          <label class="kpi-admin__field">
            <span>Scope Type</span>
            <select v-model="targetScopeType" class="kpi-admin__select">
              <option value="global">Global (Default)</option>
              <option value="domain">Domain</option>
              <option value="capability">Capability</option>
              <option value="team">Team</option>
            </select>
          </label>
          <label v-if="targetScopeType !== 'global'" class="kpi-admin__field">
            <span>Scope Entity</span>
            <select v-model="targetScopeId" class="kpi-admin__select">
              <option v-for="opt in scopeOptionsFor(targetScopeType)" :key="opt.id" :value="opt.id">
                {{ opt.name }}
              </option>
            </select>
          </label>
          <OnyxInput v-model="targetValue" label="Target Value" type="number" />
          <OnyxInput v-model="warningThreshold" label="Warning Threshold" type="number" />
          <OnyxInput v-model="criticalThreshold" label="Critical Threshold (optional)" type="number" />
          <OnyxInput v-model="targetDate" label="Target Date (YYYY-MM-DD)" placeholder="2027-06-30" />
        </div>
        <div class="kpi-admin__actions">
          <OnyxButton label="Save Target" @click="saveTarget" />
        </div>
      </OnyxCard>

      <OnyxCard>
        <OnyxHeadline is="h3">Create Custom Declarative KPI</OnyxHeadline>
        <div class="kpi-admin__grid">
          <OnyxInput v-model="newKey" label="Key" placeholder="e.g. cloud_tier1_pct" />
          <OnyxInput v-model="newName" label="Name" placeholder="e.g. Tier-1 Cloud Readiness" />
          <OnyxInput v-model="newDesc" label="Description" />
          <label class="kpi-admin__field">
            <span>Category</span>
            <select v-model="newCategory" class="kpi-admin__select">
              <option value="strategy">strategy</option>
              <option value="lifecycle">lifecycle</option>
              <option value="portfolio">portfolio</option>
              <option value="governance">governance</option>
              <option value="arm">arm</option>
              <option value="custom">custom</option>
            </select>
          </label>
          <label class="kpi-admin__field">
            <span>Calculation Type</span>
            <select v-model="newCalcType" class="kpi-admin__select">
              <option value="ratio_pct">ratio_pct (%)</option>
              <option value="count">count</option>
            </select>
          </label>
          <label class="kpi-admin__field">
            <span>Direction</span>
            <select v-model="newDirection" class="kpi-admin__select">
              <option value="higher_is_better">Higher is better</option>
              <option value="lower_is_better">Lower is better</option>
            </select>
          </label>
          <OnyxInput v-model="newBaseField" label="Base Filter Field" placeholder="type" />
          <OnyxInput v-model="newBaseValue" label="Base Filter Value" placeholder="Application" />
          <OnyxInput v-if="newCalcType === 'ratio_pct'" v-model="newMatchField" label="Matching Field" placeholder="attr:hosting_model" />
          <OnyxInput v-if="newCalcType === 'ratio_pct'" v-model="newMatchValue" label="Matching Value" placeholder="Cloud" />
          <OnyxInput v-model="newDefaultTarget" label="Default Target" type="number" />
          <OnyxInput v-model="newDefaultWarning" label="Default Warning" type="number" />
        </div>
        <div class="kpi-admin__actions">
          <OnyxButton label="Create KPI" @click="createCustomKPI" />
        </div>
      </OnyxCard>
    </div>
  </div>
</template>

<style scoped lang="scss">
.kpi-admin {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-lg);

  &__sub {
    font-size: 0.78rem;
    color: var(--onyx-color-text-icons-neutral-medium);
  }

  &__target-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--onyx-spacing-xs);
    font-size: 0.85rem;
  }

  &__forms {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(22rem, 1fr));
    gap: var(--onyx-spacing-md);
  }

  &__grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
    gap: var(--onyx-spacing-sm);
    margin-top: var(--onyx-spacing-sm);
  }

  &__field {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font-size: 0.85rem;
  }

  &__select {
    padding: 0.45rem 0.6rem;
    border-radius: var(--onyx-radius-sm);
    border: 1px solid var(--onyx-color-component-border-neutral);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &__actions {
    margin-top: var(--onyx-spacing-md);
  }

  &__msg {
    margin: 0;
    font-size: 0.875rem;
    &--ok {
      color: var(--onyx-color-text-icons-success-intense);
    }
    &--err {
      color: var(--onyx-color-text-icons-danger-intense);
    }
  }
}
</style>
