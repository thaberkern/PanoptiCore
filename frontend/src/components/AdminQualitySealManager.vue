<script setup lang="ts">
import { OnyxButton, OnyxTable } from "sit-onyx";
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  apiClient,
  type CapabilityLevelDTO,
  type QualitySealTypeIntervalDTO,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const authStore = useAuthStore();

const defaultIntervalDays = ref(180);
const reminderLeadDays = ref(14);
const capabilityLevels = ref<CapabilityLevelDTO[]>([]);
// Values may arrive as numbers from <input type="number"> v-model; always normalise via String().
const typeIntervalEdits = ref<Record<string, string | number>>({});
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
      label: `Capability · L${lvl.level_number} ${lvl.name}`,
    }));
  if (capRows.length === 0) {
    capRows.push({
      key: "Capability:0",
      metaTypeKey: "Capability",
      capabilityLevelNumber: null,
      label: `Capability · ${t("admin.allLevels")}`,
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
      label: "SoftwareComponent",
    },
    {
      key: "MicroComponent:0",
      metaTypeKey: "MicroComponent",
      capabilityLevelNumber: null,
      label: "MicroComponent",
    },
    { key: "Domain:0", metaTypeKey: "Domain", capabilityLevelNumber: null, label: "Domain" },
    { key: "Team:0", metaTypeKey: "Team", capabilityLevelNumber: null, label: "Team" },
    { key: "DataObject:0", metaTypeKey: "DataObject", capabilityLevelNumber: null, label: "DataObject" },
    { key: "Service:0", metaTypeKey: "Service", capabilityLevelNumber: null, label: "Service" },
    {
      key: "BusinessFunction:0",
      metaTypeKey: "BusinessFunction",
      capabilityLevelNumber: null,
      label: "BusinessFunction",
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
    errorMessage.value = err instanceof Error ? err.message : t("qsealAdmin.errors.load");
  }
}

async function saveSettings() {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";

  const typeIntervals: QualitySealTypeIntervalDTO[] = [];
  for (const row of assetTypeRows.value) {
    const raw = String(typeIntervalEdits.value[row.key] ?? "").trim();
    if (raw === "") continue;
    const parsed = Number(raw);
    if (!Number.isInteger(parsed) || parsed <= 0) {
      errorMessage.value = t("qsealAdmin.errors.interval", { label: row.label });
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
    statusMessage.value = t("qsealAdmin.saved");
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("qsealAdmin.errors.save");
  }
}

onMounted(async () => {
  await loadSettingsAndMeta();
});
</script>

<template>
  <form class="pc-page" @submit.prevent="saveSettings">
    <section class="pc-section">
      <div class="pc-section__head">
        <h3 class="pc-section__title">{{ t("qsealAdmin.defaultsTitle") }}</h3>
      </div>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("qsealAdmin.defaultInterval") }}</span>
          <input v-model.number="defaultIntervalDays" type="number" min="1" required />
        </label>
        <label class="pc-field">
          <span>{{ t("qsealAdmin.reminderLead") }}</span>
          <input v-model.number="reminderLeadDays" type="number" min="0" required />
        </label>
      </div>
    </section>

    <section class="pc-section">
      <div class="pc-section__head">
        <div>
          <h3 class="pc-section__title">{{ t("qsealAdmin.perTypeTitle") }}</h3>
          <p class="pc-section__desc">{{ t("qsealAdmin.perTypeHint", { days: defaultIntervalDays }) }}</p>
        </div>
      </div>
      <OnyxTable>
        <template #head>
          <tr>
            <th>{{ t("qsealAdmin.colType") }}</th>
            <th>{{ t("qsealAdmin.colInterval") }}</th>
          </tr>
        </template>
        <tr v-for="row in assetTypeRows" :key="row.key">
          <td class="qseal-admin__label">{{ row.label }}</td>
          <td>
            <input
              v-model="typeIntervalEdits[row.key]"
              type="number"
              min="1"
              class="pc-input--sm qseal-admin__interval"
              :placeholder="t('qsealAdmin.inherit', { days: defaultIntervalDays })"
              :aria-label="`${row.label}: ${t('qsealAdmin.colInterval')}`"
            />
          </td>
        </tr>
      </OnyxTable>
    </section>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok" role="status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

    <div class="pc-form-actions">
      <OnyxButton :label="t('admin.save')" type="submit" />
    </div>
  </form>
</template>

<style scoped>
.qseal-admin__label {
  font-weight: 500;
}

.qseal-admin__interval {
  width: 10rem;
}
</style>
