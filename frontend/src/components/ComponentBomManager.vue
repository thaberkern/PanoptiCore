<script setup lang="ts">
import {
  OnyxButton,
  OnyxCard,
  OnyxEmpty,
  OnyxInput,
  OnyxLink,
  OnyxTable,
  OnyxTag,
} from "sit-onyx";
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { apiClient, type BOMEntryDTO } from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const props = defineProps<{
  componentId: string;
}>();

const { t } = useI18n();
const authStore = useAuthStore();

const entries = ref<BOMEntryDTO[]>([]);
const includeChildren = ref(true);
const importMode = ref<"replace" | "merge">("replace");

const newName = ref("");
const newVersion = ref("");
const newVendor = ref("");
const newPkgType = ref("framework");
const newLicense = ref("");
const newPurl = ref("");

const statusMessage = ref("");
const errorMessage = ref("");

const canWrite = computed(
  () =>
    authStore.hasRole("Contributor") ||
    authStore.hasRole("Architect") ||
    authStore.hasRole("Admin"),
);

async function loadBOM() {
  if (!authStore.accessToken || !props.componentId) return;
  errorMessage.value = "";
  try {
    const res = await apiClient.listBOMEntries(
      authStore.accessToken,
      props.componentId,
      includeChildren.value,
    );
    entries.value = res.items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to load SBOM";
  }
}

async function handleAdd() {
  if (!authStore.accessToken || !newName.value.trim() || !newVersion.value.trim()) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.addBOMEntry(authStore.accessToken, props.componentId, {
      name: newName.value.trim(),
      version: newVersion.value.trim(),
      vendor: newVendor.value.trim(),
      package_type: newPkgType.value,
      license: newLicense.value.trim(),
      purl: newPurl.value.trim(),
    });
    newName.value = "";
    newVersion.value = "";
    newVendor.value = "";
    newLicense.value = "";
    newPurl.value = "";
    statusMessage.value = t("bom.addedSuccess");
    await loadBOM();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to add BOM entry";
  }
}

async function handleDelete(entryId: string) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteBOMEntry(authStore.accessToken, props.componentId, entryId);
    entries.value = entries.value.filter((e) => e.id !== entryId);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to delete BOM entry";
  }
}

async function handleFileUpload(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file || !authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    const text = await file.text();
    const res = await apiClient.importBOM(authStore.accessToken, props.componentId, text, importMode.value);
    statusMessage.value = t("bom.importSuccess", { count: res.imported, format: res.format });
    await loadBOM();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "SBOM import failed";
  } finally {
    input.value = "";
  }
}

watch(() => props.componentId, loadBOM);
onMounted(loadBOM);
</script>

<template>
  <div class="bom-mgr">
    <div class="bom-mgr__top">
      <label class="bom-mgr__check">
        <input v-model="includeChildren" type="checkbox" @change="loadBOM" />
        <span>{{ t("bom.includeChildren") }}</span>
      </label>

      <div v-if="canWrite" class="bom-mgr__import">
        <select v-model="importMode" class="bom-mgr__select">
          <option value="replace">{{ t("bom.modeReplace") }}</option>
          <option value="merge">{{ t("bom.modeMerge") }}</option>
        </select>
        <label class="bom-mgr__upload-btn">
          <span>{{ t("bom.importAction") }}</span>
          <input type="file" accept=".json,application/json" hidden @change="handleFileUpload" />
        </label>
      </div>
    </div>

    <OnyxCard v-if="canWrite">
      <form class="bom-mgr__form" @submit.prevent="handleAdd">
        <OnyxInput v-model="newName" :label="t('bom.colName')" placeholder="e.g. spring-boot" required />
        <OnyxInput v-model="newVersion" :label="t('bom.colVersion')" placeholder="e.g. 1.5.19" required />
        <OnyxInput v-model="newVendor" :label="t('bom.colVendor')" placeholder="e.g. VMware" />
        <label class="bom-mgr__field">
          <span>{{ t("bom.colType") }}</span>
          <select v-model="newPkgType" class="bom-mgr__select">
            <option value="framework">framework</option>
            <option value="library">library</option>
            <option value="runtime">runtime</option>
            <option value="os">os</option>
            <option value="container">container</option>
          </select>
        </label>
        <OnyxInput v-model="newLicense" :label="t('bom.colLicense')" placeholder="e.g. Apache-2.0" />
        <OnyxButton :label="t('bom.addAction')" type="submit" />
      </form>
    </OnyxCard>

    <p v-if="statusMessage" class="bom-mgr__status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="bom-mgr__error">{{ errorMessage }}</p>

    <OnyxTable striped>
      <template #head>
        <tr>
          <th>{{ t("bom.colName") }}</th>
          <th>{{ t("bom.colVersion") }}</th>
          <th>{{ t("bom.colVendor") }}</th>
          <th>{{ t("bom.colType") }}</th>
          <th>{{ t("bom.colLicense") }}</th>
          <th>{{ t("bom.colSource") }}</th>
          <th v-if="includeChildren">{{ t("bom.colOrigin") }}</th>
          <th v-if="canWrite">{{ t("admin.colActions") }}</th>
        </tr>
      </template>

      <tr v-for="entry in entries" :key="entry.id">
        <td><strong>{{ entry.name }}</strong></td>
        <td><code>{{ entry.version }}</code></td>
        <td>{{ entry.vendor || "—" }}</td>
        <td><OnyxTag :label="entry.package_type" color="neutral" density="compact" /></td>
        <td>{{ entry.license || "—" }}</td>
        <td><OnyxTag :label="entry.source" color="info" density="compact" /></td>
        <td v-if="includeChildren">
          <OnyxLink
            v-if="entry.source_component_id && entry.source_component_id !== componentId"
            :href="`/inventory/${entry.source_component_id}`"
          >
            {{ entry.source_component_name || entry.source_component_id }}
          </OnyxLink>
          <span v-else>{{ t("bom.directOrigin") }}</span>
        </td>
        <td v-if="canWrite">
          <OnyxButton
            v-if="entry.component_id === componentId"
            :label="t('admin.delete')"
            color="danger"
            mode="outline"
            density="compact"
            @click="handleDelete(entry.id)"
          />
        </td>
      </tr>

      <template #empty>
        <OnyxEmpty>{{ t("bom.empty") }}</OnyxEmpty>
      </template>
    </OnyxTable>
  </div>
</template>

<style scoped lang="scss">
.bom-mgr {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-md);

  &__top {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: var(--onyx-spacing-sm);
  }

  &__check {
    display: inline-flex;
    align-items: center;
    gap: var(--onyx-spacing-2xs);
    font-size: 0.875rem;
    cursor: pointer;
  }

  &__import {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }

  &__upload-btn {
    display: inline-flex;
    align-items: center;
    height: 2.25rem;
    padding: 0 var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-base-primary-500);
    border-radius: var(--onyx-radius-sm);
    color: var(--onyx-color-base-primary-500);
    font-size: 0.875rem;
    font-weight: 600;
    cursor: pointer;
  }

  &__form {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
    gap: var(--onyx-spacing-sm);
    align-items: flex-end;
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
