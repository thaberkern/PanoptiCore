<script setup lang="ts">
import { iconCheck, iconTrash } from "@sit-onyx/icons";
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxIconButton, OnyxInput, OnyxTable, OnyxTag } from "sit-onyx";
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  apiClient,
  type CapabilityLevelDTO,
  type ComponentDTO,
  type QualitySealTypeIntervalDTO,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const { locale } = useI18n();
const authStore = useAuthStore();

const defaultIntervalDays = ref(180);
const reminderLeadDays = ref(14);
const capabilityLevels = ref<CapabilityLevelDTO[]>([]);
const typeIntervalEdits = ref<Record<string, string>>({});
const assets = ref<ComponentDTO[]>([]);
const total = ref(0);
const searchQuery = ref("");
const filterType = ref("");
const filterStatus = ref("");
const intervalEdits = ref<Record<string, string>>({});
const statusMessage = ref("");
const errorMessage = ref("");

interface AssetTypeRow {
  key: string;
  metaTypeKey: string;
  capabilityLevelNumber: number | null;
  label: string;
}

const assetTypeRows = computed<AssetTypeRow[]>(() => {
  const capRows: AssetTypeRow[] = [...capabilityLevels.value]
    .sort((a, b) => a.level_number - b.level_number)
    .map((lvl) => ({
      key: `Capability:${lvl.level_number}`,
      metaTypeKey: "Capability",
      capabilityLevelNumber: lvl.level_number,
      label: `Capability — Level ${lvl.level_number} (${lvl.name})`,
    }));
  if (capRows.length === 0) {
    capRows.push({
      key: "Capability:0",
      metaTypeKey: "Capability",
      capabilityLevelNumber: null,
      label: "Capability (All Levels)",
    });
  }
  return [
    ...capRows,
    { key: "Product:0", metaTypeKey: "Product", capabilityLevelNumber: null, label: "Product" },
    { key: "Application:0", metaTypeKey: "Application", capabilityLevelNumber: null, label: "Application" },
    {
      key: "SoftwareComponent:0",
      metaTypeKey: "SoftwareComponent",
      capabilityLevelNumber: null,
      label: "Component (SoftwareComponent)",
    },
    {
      key: "MicroComponent:0",
      metaTypeKey: "MicroComponent",
      capabilityLevelNumber: null,
      label: "Micro Component (MicroComponent)",
    },
    { key: "Domain:0", metaTypeKey: "Domain", capabilityLevelNumber: null, label: "Domain" },
    { key: "Team:0", metaTypeKey: "Team", capabilityLevelNumber: null, label: "Team" },
    { key: "DataObject:0", metaTypeKey: "DataObject", capabilityLevelNumber: null, label: "Data Object (DataObject)" },
    { key: "Service:0", metaTypeKey: "Service", capabilityLevelNumber: null, label: "Service" },
    {
      key: "BusinessFunction:0",
      metaTypeKey: "BusinessFunction",
      capabilityLevelNumber: null,
      label: "Business Function (BusinessFunction)",
    },
  ];
});

function rowKey(metaTypeKey: string, levelNum?: number | null): string {
  return `${metaTypeKey}:${levelNum ?? 0}`;
}

async function loadSettingsAndMeta() {
  if (!authStore.accessToken) return;
  try {
    const [cfg, mm] = await Promise.all([
      apiClient.getQualitySealSettings(authStore.accessToken),
      apiClient.getMetaModel(authStore.accessToken),
    ]);
    defaultIntervalDays.value = cfg.default_interval_days;
    reminderLeadDays.value = cfg.reminder_lead_days;
    capabilityLevels.value = mm.capability_levels ?? [];

    const nextTypeEdits: Record<string, string> = {};
    for (const ti of cfg.type_intervals ?? []) {
      nextTypeEdits[rowKey(ti.meta_type_key, ti.capability_level_number)] = String(ti.interval_days);
    }
    typeIntervalEdits.value = nextTypeEdits;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to load quality seal settings";
  }
}

async function saveSettings() {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";

  const typeIntervals: QualitySealTypeIntervalDTO[] = [];
  for (const row of assetTypeRows.value) {
    const raw = (typeIntervalEdits.value[row.key] ?? "").trim();
    if (raw === "") continue;
    const parsed = Number(raw);
    if (!Number.isInteger(parsed) || parsed <= 0) {
      errorMessage.value = `Interval for ${row.label} must be a positive integer (days).`;
      return;
    }
    typeIntervals.push({
      meta_type_key: row.metaTypeKey,
      capability_level_number: row.capabilityLevelNumber,
      interval_days: parsed,
    });
  }

  try {
    const updated = await apiClient.updateQualitySealSettings(authStore.accessToken, {
      default_interval_days: Number(defaultIntervalDays.value),
      reminder_lead_days: Number(reminderLeadDays.value),
      type_intervals: typeIntervals,
    });
    defaultIntervalDays.value = updated.default_interval_days;
    reminderLeadDays.value = updated.reminder_lead_days;
    statusMessage.value = "Quality seal settings & asset type intervals saved.";
    await loadAssets();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save settings";
  }
}

async function loadAssets() {
  if (!authStore.accessToken) return;
  try {
    const page = await apiClient.listQualitySealAssets(authStore.accessToken, {
      q: searchQuery.value || undefined,
      type: filterType.value || undefined,
      status: filterStatus.value || undefined,
      limit: 100,
    });
    assets.value = page.items;
    total.value = page.total;
    const nextEdits: Record<string, string> = {};
    for (const item of page.items) {
      nextEdits[item.id] = item.quality_seal_interval_days != null ? String(item.quality_seal_interval_days) : "";
    }
    intervalEdits.value = nextEdits;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to load assets";
  }
}

async function saveAssetInterval(assetId: string) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  const raw = (intervalEdits.value[assetId] ?? "").trim();
  const parsed = raw === "" ? null : Number(raw);
  if (parsed !== null && (!Number.isInteger(parsed) || parsed <= 0)) {
    errorMessage.value = "Interval must be a positive integer (days) or empty for type/global default.";
    return;
  }
  try {
    await apiClient.setQualitySealAssetInterval(authStore.accessToken, assetId, parsed);
    statusMessage.value = "Asset interval updated.";
    await loadAssets();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to update asset interval";
  }
}

async function resetAssetInterval(assetId: string) {
  intervalEdits.value[assetId] = "";
  await saveAssetInterval(assetId);
}

function sealColor(c: ComponentDTO): "success" | "warning" | "danger" | "neutral" {
  if (c.quality_seal_expiring_soon) return "warning";
  if (c.quality_seal_status === "valid") return "success";
  if (c.quality_seal_status === "broken") return "danger";
  return "neutral";
}

onMounted(async () => {
  await loadSettingsAndMeta();
  await loadAssets();
});
</script>

<template>
  <div class="qseal-admin">
    <p v-if="statusMessage" class="qseal-admin__status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="qseal-admin__error">{{ errorMessage }}</p>

    <OnyxCard>
      <OnyxHeadline is="h2">Global Defaults &amp; Intervals per Asset Type / Capability Level</OnyxHeadline>
      <form class="qseal-admin__settings-wrap" @submit.prevent="saveSettings">
        <div class="qseal-admin__settings-form">
          <OnyxInput
            v-model="defaultIntervalDays"
            type="number"
            min="1"
            label="Global Default Interval (Days)"
            required
          />
          <OnyxInput
            v-model="reminderLeadDays"
            type="number"
            min="0"
            label="Email Reminder Lead Time (Days before expiry)"
            required
          />
        </div>

        <OnyxTable>
          <template #head>
            <tr>
              <th>Asset Type / Capability Level</th>
              <th>Interval (Days, empty = Global Default {{ defaultIntervalDays }}d)</th>
            </tr>
          </template>
          <tr v-for="row in assetTypeRows" :key="row.key">
            <td><strong>{{ row.label }}</strong></td>
            <td>
              <input
                v-model="typeIntervalEdits[row.key]"
                type="number"
                min="1"
                :placeholder="`${defaultIntervalDays} (global)`"
                class="qseal-admin__interval-input"
              />
            </td>
          </tr>
        </OnyxTable>

        <div>
          <OnyxButton label="Save Intervals &amp; Defaults" type="submit" />
        </div>
      </form>
    </OnyxCard>

    <OnyxCard>
      <div class="qseal-admin__toolbar">
        <OnyxHeadline is="h2">Individual Asset Overrides ({{ total }})</OnyxHeadline>
        <div class="qseal-admin__filters">
          <OnyxInput
            v-model="searchQuery"
            label="Search assets"
            hide-label
            placeholder="Search asset or owner..."
            @keyup.enter="loadAssets"
          />
          <select v-model="filterType" class="qseal-admin__select" @change="loadAssets">
            <option value="">All Asset Types</option>
            <option value="Capability">Capability (L1–Lx)</option>
            <option value="Product">Product</option>
            <option value="Application">Application</option>
            <option value="SoftwareComponent">Component</option>
            <option value="MicroComponent">Micro Component</option>
            <option value="Domain">Domain</option>
            <option value="Team">Team</option>
            <option value="DataObject">Data Object</option>
            <option value="Service">Service</option>
            <option value="BusinessFunction">Business Function</option>
          </select>
          <select v-model="filterStatus" class="qseal-admin__select" @change="loadAssets">
            <option value="">All Statuses</option>
            <option value="valid">Valid</option>
            <option value="expiring_soon">Expiring Soon</option>
            <option value="broken">Broken</option>
            <option value="unverified">Unverified</option>
          </select>
          <OnyxButton label="Filter" mode="outline" @click="loadAssets" />
        </div>
      </div>

      <OnyxTable>
        <template #head>
          <tr>
            <th>Asset</th>
            <th>Type</th>
            <th>Owner</th>
            <th>Status</th>
            <th>Effective Interval</th>
            <th>Expires</th>
            <th>Asset Override (Days)</th>
            <th>Actions</th>
          </tr>
        </template>
        <tr v-for="asset in assets" :key="asset.id">
          <td><strong>{{ asset.name }}</strong></td>
          <td>{{ asset.type }}</td>
          <td>{{ asset.owner_user?.display_name || asset.owner_user?.email || "—" }}</td>
          <td>
            <OnyxTag
              :label="asset.quality_seal_expiring_soon ? 'Expiring Soon' : (asset.quality_seal_status || 'unverified')"
              :color="sealColor(asset)"
            />
          </td>
          <td>{{ asset.quality_seal_effective_interval_days ?? defaultIntervalDays }}d</td>
          <td>
            {{ asset.quality_seal_expires_at ? new Date(asset.quality_seal_expires_at).toLocaleDateString(locale) : "—" }}
          </td>
          <td>
            <input
              v-model="intervalEdits[asset.id]"
              type="number"
              min="1"
              :placeholder="`${asset.quality_seal_effective_interval_days ?? defaultIntervalDays} (inherited)`"
              class="qseal-admin__interval-input"
            />
          </td>
          <td class="qseal-admin__actions">
            <OnyxIconButton
              :icon="iconCheck"
              label="Save asset override"
              color="primary"
              @click="saveAssetInterval(asset.id)"
            />
            <OnyxIconButton
              v-if="asset.quality_seal_interval_days != null"
              :icon="iconTrash"
              label="Reset to type/global default"
              color="danger"
              @click="resetAssetInterval(asset.id)"
            />
          </td>
        </tr>
      </OnyxTable>
    </OnyxCard>
  </div>
</template>

<style scoped>
.qseal-admin {
  display: grid;
  gap: var(--onyx-spacing-md);
}

.qseal-admin__settings-wrap {
  display: grid;
  gap: var(--onyx-spacing-md);
  margin-top: var(--onyx-spacing-sm);
}

.qseal-admin__settings-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: var(--onyx-spacing-md);
  align-items: end;
}

.qseal-admin__toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--onyx-spacing-sm);
  margin-bottom: var(--onyx-spacing-md);
}

.qseal-admin__filters {
  display: flex;
  gap: var(--onyx-spacing-xs);
  flex-wrap: wrap;
  align-items: center;
}

.qseal-admin__select,
.qseal-admin__interval-input {
  padding: 0.45rem 0.6rem;
  border-radius: var(--onyx-radius-sm);
  border: 1px solid var(--onyx-color-base-neutral-300);
  background: var(--onyx-color-base-background-blank);
  color: var(--onyx-color-text-icons-neutral-intense);
}

.qseal-admin__interval-input {
  width: 160px;
}

.qseal-admin__actions {
  display: flex;
  gap: var(--onyx-spacing-2xs);
}

.qseal-admin__status {
  color: var(--onyx-color-text-icons-success-intense);
}

.qseal-admin__error {
  color: var(--onyx-color-text-icons-danger-intense);
}
</style>
