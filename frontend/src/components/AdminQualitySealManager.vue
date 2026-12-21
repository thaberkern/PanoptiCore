<script setup lang="ts">
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxInput, OnyxTable } from "sit-onyx";
import { computed, onMounted, ref } from "vue";
import {
  apiClient,
  type CapabilityLevelDTO,
  type QualitySealTypeIntervalDTO,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const authStore = useAuthStore();

const defaultIntervalDays = ref(180);
const reminderLeadDays = ref(14);
const capabilityLevels = ref<CapabilityLevelDTO[]>([]);
const typeIntervalEdits = ref<Record<string, string>>({});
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
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save settings";
  }
}

onMounted(async () => {
  await loadSettingsAndMeta();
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

.qseal-admin__interval-input {
  width: 160px;
  padding: 0.45rem 0.6rem;
  border-radius: var(--onyx-radius-sm);
  border: 1px solid var(--onyx-color-base-neutral-300);
  background: var(--onyx-color-base-background-blank);
  color: var(--onyx-color-text-icons-neutral-intense);
}

.qseal-admin__status {
  color: var(--onyx-color-text-icons-success-intense);
}

.qseal-admin__error {
  color: var(--onyx-color-text-icons-danger-intense);
}
</style>
