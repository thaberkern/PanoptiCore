<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HTable, HTag } from "@/components/ui";
import { apiClient, type BOMEntryDTO } from "@/api/client";
import { confirmDelete } from "@/composables/confirmDelete";
import { useAuthStore } from "@/stores/auth";

const props = defineProps<{
  componentId: string;
}>();

const { t } = useI18n();
const authStore = useAuthStore();

const PACKAGE_TYPES = ["framework", "library", "runtime", "os", "container"];

const entries = ref<BOMEntryDTO[]>([]);
const includeChildren = ref(true);
const importMode = ref<"replace" | "merge">("replace");
const query = ref("");
const showAddForm = ref(false);
const fileInput = ref<HTMLInputElement | null>(null);

const newName = ref("");
const newVersion = ref("");
const newVendor = ref("");
const newPkgType = ref("framework");
const newLicense = ref("");
const newPurl = ref("");

const statusMessage = ref("");
const errorMessage = ref("");

const canWrite = computed(
  () => authStore.hasRole("Contributor") || authStore.hasRole("Architect") || authStore.hasRole("Admin"),
);

const filteredEntries = computed(() => {
  const q = query.value.trim().toLowerCase();
  if (!q) return entries.value;
  return entries.value.filter((e) =>
    `${e.name} ${e.version} ${e.vendor} ${e.license} ${e.package_type}`.toLowerCase().includes(q),
  );
});

async function loadBOM() {
  if (!authStore.accessToken || !props.componentId) return;
  errorMessage.value = "";
  try {
    const res = await apiClient.listBOMEntries(authStore.accessToken, props.componentId, includeChildren.value);
    entries.value = res.items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("bom.errors.load");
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
    showAddForm.value = false;
    statusMessage.value = t("bom.addedSuccess");
    await loadBOM();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("bom.errors.add");
  }
}

async function handleDelete(entry: BOMEntryDTO) {
  if (!authStore.accessToken) return;
  if (!(await confirmDelete(`${entry.name} ${entry.version}`))) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteBOMEntry(authStore.accessToken, props.componentId, entry.id);
    entries.value = entries.value.filter((e) => e.id !== entry.id);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("bom.errors.remove");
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
    errorMessage.value = err instanceof Error ? err.message : t("bom.errors.import");
  } finally {
    input.value = "";
  }
}

watch(() => props.componentId, loadBOM);
watch(includeChildren, loadBOM);
onMounted(loadBOM);
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <div class="pc-search">
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="11" cy="11" r="8" />
          <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
        </svg>
        <input v-model="query" type="search" :placeholder="t('bom.searchPlaceholder')" :aria-label="t('bom.searchPlaceholder')" />
      </div>
      <label class="pc-check">
        <input v-model="includeChildren" type="checkbox" />
        <span>{{ t("bom.includeChildren") }}</span>
      </label>
      <span class="pc-toolbar__spacer" />
      <template v-if="canWrite">
        <select v-model="importMode" :aria-label="t('bom.importHint')">
          <option value="replace">{{ t("bom.modeReplace") }}</option>
          <option value="merge">{{ t("bom.modeMerge") }}</option>
        </select>
        <HButton :label="t('bom.importAction')" :title="t('bom.importFormats')" variant="secondary" @click="fileInput?.click()" />
        <input ref="fileInput" type="file" accept=".json,application/json" hidden @change="handleFileUpload" />
        <HButton :label="t('bom.newEntry')" @click="showAddForm = !showAddForm" />
      </template>
    </div>

    <form v-if="canWrite && showAddForm" class="pc-section pc-section--tinted pc-form" @submit.prevent="handleAdd">
      <div class="pc-section__head">
        <h3 class="pc-section__title">{{ t("bom.newEntryTitle") }}</h3>
      </div>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("bom.colName") }} *</span>
          <input v-model="newName" type="text" required placeholder="spring-boot" />
        </label>
        <label class="pc-field">
          <span>{{ t("bom.colVersion") }} *</span>
          <input v-model="newVersion" type="text" required placeholder="3.4.1" />
        </label>
        <label class="pc-field">
          <span>{{ t("bom.colVendor") }}</span>
          <input v-model="newVendor" type="text" placeholder="VMware" />
        </label>
      </div>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("bom.colType") }}</span>
          <select v-model="newPkgType">
            <option v-for="pt in PACKAGE_TYPES" :key="pt" :value="pt">{{ pt }}</option>
          </select>
        </label>
        <label class="pc-field">
          <span>{{ t("bom.colLicense") }}</span>
          <input v-model="newLicense" type="text" placeholder="Apache-2.0" />
        </label>
        <label class="pc-field">
          <span>{{ t("bom.purl") }}</span>
          <input v-model="newPurl" type="text" placeholder="pkg:maven/org.springframework.boot/spring-boot@3.4.1" />
        </label>
      </div>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="showAddForm = false" />
        <HButton :label="t('bom.addAction')" type="submit" />
      </div>
    </form>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok" role="status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

    <div v-if="filteredEntries.length === 0" class="pc-empty">
      <p class="pc-empty__title">{{ t("bom.emptyTitle") }}</p>
      <p class="pc-empty__text">{{ t("bom.empty") }}</p>
    </div>

    <HTable v-else>
      <template #head>
        <tr>
          <th>{{ t("bom.colName") }}</th>
          <th>{{ t("bom.colVersion") }}</th>
          <th>{{ t("bom.colVendor") }}</th>
          <th>{{ t("bom.colType") }}</th>
          <th>{{ t("bom.colLicense") }}</th>
          <th>{{ t("bom.colSource") }}</th>
          <th v-if="includeChildren">{{ t("bom.colOrigin") }}</th>
          <th v-if="canWrite"><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>

      <tr v-for="entry in filteredEntries" :key="entry.id">
        <td class="bom__name">{{ entry.name }}</td>
        <td class="pc-mono">{{ entry.version }}</td>
        <td>{{ entry.vendor || "—" }}</td>
        <td><HTag :label="entry.package_type" color="neutral" /></td>
        <td>{{ entry.license || "—" }}</td>
        <td><HTag :label="entry.source" color="info" /></td>
        <td v-if="includeChildren">
          <RouterLink
            v-if="entry.source_component_id && entry.source_component_id !== componentId"
            :to="`/inventory/${entry.source_component_id}`"
            class="pc-name-link"
          >
            {{ entry.source_component_name || entry.source_component_id }}
          </RouterLink>
          <span v-else class="pc-muted">{{ t("bom.directOrigin") }}</span>
        </td>
        <td v-if="canWrite" class="pc-row-actions">
          <HIconButton
            v-if="entry.component_id === componentId"
            :icon="iconTrash"
            :label="t('common.delete')"
            tone="danger"
            @click="handleDelete(entry)"
          />
        </td>
      </tr>
    </HTable>
  </div>
</template>

<style scoped lang="scss">
.bom__name {
  font-weight: 500;
}
</style>
