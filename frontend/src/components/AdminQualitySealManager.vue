<script setup lang="ts">
import { iconCheck, iconTrash } from "@sit-onyx/icons";
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxIconButton, OnyxInput, OnyxTable, OnyxTag } from "sit-onyx";
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { apiClient, type ComponentDTO } from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const { locale } = useI18n();
const authStore = useAuthStore();

const defaultIntervalDays = ref(180);
const reminderLeadDays = ref(14);
const assets = ref<ComponentDTO[]>([]);
const total = ref(0);
const searchQuery = ref("");
const filterType = ref("");
const filterStatus = ref("");
const intervalEdits = ref<Record<string, string>>({});
const statusMessage = ref("");
const errorMessage = ref("");

async function loadSettings() {
  if (!authStore.accessToken) return;
  try {
    const cfg = await apiClient.getQualitySealSettings(authStore.accessToken);
    defaultIntervalDays.value = cfg.default_interval_days;
    reminderLeadDays.value = cfg.reminder_lead_days;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to load quality seal settings";
  }
}

async function saveSettings() {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    const updated = await apiClient.updateQualitySealSettings(authStore.accessToken, {
      default_interval_days: Number(defaultIntervalDays.value),
      reminder_lead_days: Number(reminderLeadDays.value),
    });
    defaultIntervalDays.value = updated.default_interval_days;
    reminderLeadDays.value = updated.reminder_lead_days;
    statusMessage.value = "Global quality seal settings saved.";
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
    errorMessage.value = "Interval must be a positive integer (days) or empty for global default.";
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
  await Promise.all([loadSettings(), loadAssets()]);
});
</script>

<template>
  <div class="qseal-admin">
    <p v-if="statusMessage" class="qseal-admin__status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="qseal-admin__error">{{ errorMessage }}</p>

    <OnyxCard>
      <OnyxHeadline is="h2">Global Quality Seal Defaults</OnyxHeadline>
      <form class="qseal-admin__settings-form" @submit.prevent="saveSettings">
        <OnyxInput
          v-model="defaultIntervalDays"
          type="number"
          min="1"
          label="Default Confirmation Interval (Days)"
          required
        />
        <OnyxInput
          v-model="reminderLeadDays"
          type="number"
          min="0"
          label="Email Reminder Lead Time (Days before expiry)"
          required
        />
        <div>
          <OnyxButton label="Save Defaults" type="submit" />
        </div>
      </form>
    </OnyxCard>

    <OnyxCard>
      <div class="qseal-admin__toolbar">
        <OnyxHeadline is="h2">Per-Asset Confirmation Intervals ({{ total }})</OnyxHeadline>
        <div class="qseal-admin__filters">
          <OnyxInput
            v-model="searchQuery"
            label="Search assets"
            hide-label
            placeholder="Search asset or owner..."
            @keyup.enter="loadAssets"
          />
          <select v-model="filterType" class="qseal-admin__select" @change="loadAssets">
            <option value="">All Types (App+)</option>
            <option value="Application">Application</option>
            <option value="Product">Product</option>
            <option value="Capability">Capability</option>
            <option value="Domain">Domain</option>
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
            <th>Expires</th>
            <th>Custom Interval (Days)</th>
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
          <td>
            {{ asset.quality_seal_expires_at ? new Date(asset.quality_seal_expires_at).toLocaleDateString(locale) : "—" }}
          </td>
          <td>
            <input
              v-model="intervalEdits[asset.id]"
              type="number"
              min="1"
              :placeholder="`${defaultIntervalDays} (default)`"
              class="qseal-admin__interval-input"
            />
          </td>
          <td class="qseal-admin__actions">
            <OnyxIconButton
              :icon="iconCheck"
              label="Save custom interval"
              color="primary"
              @click="saveAssetInterval(asset.id)"
            />
            <OnyxIconButton
              v-if="asset.quality_seal_interval_days != null"
              :icon="iconTrash"
              label="Reset to global default"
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

.qseal-admin__settings-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: var(--onyx-spacing-md);
  align-items: end;
  margin-top: var(--onyx-spacing-sm);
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
  width: 140px;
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
