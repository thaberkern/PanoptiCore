<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { iconEdit, iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HTag } from "@/components/ui";
import { apiClient, type ADRTypeDTO, type ArchitectureDecisionDTO } from "@/api/client";
import AdrForm from "@/components/AdrForm.vue";
import { confirmDelete } from "@/composables/confirmDelete";
import { formatDate } from "@/utils/format";
import { useAuthStore } from "@/stores/auth";
import { adrStatusColor } from "@/utils/adr";

const props = defineProps<{
  componentId: string;
  componentType: string;
}>();

const { t, locale } = useI18n();
const authStore = useAuthStore();

const adrs = ref<ArchitectureDecisionDTO[]>([]);
const adrTypes = ref<ADRTypeDTO[]>([]);
const includeDescendants = ref(true);
const loading = ref(false);
const errorMsg = ref("");
const statusMsg = ref("");
const formError = ref("");
const expandedId = ref("");

const showForm = ref(false);
const editing = ref<ArchitectureDecisionDTO | null>(null);

const canWrite = computed(() => {
  const roles = authStore.principal?.roles ?? [];
  return roles.includes("Contributor") || roles.includes("Architect") || roles.includes("Admin");
});

const canDelete = computed(() => {
  const roles = authStore.principal?.roles ?? [];
  return roles.includes("Architect") || roles.includes("Admin");
});

const allowedTypes = computed(() =>
  adrTypes.value.filter(
    (tp) => !tp.allowed_meta_types?.length || tp.allowed_meta_types.includes(props.componentType),
  ),
);

function toggle(id: string) {
  expandedId.value = expandedId.value === id ? "" : id;
}

function openCreateForm() {
  editing.value = null;
  formError.value = "";
  showForm.value = true;
}

function openEditForm(adr: ArchitectureDecisionDTO) {
  editing.value = adr;
  formError.value = "";
  showForm.value = true;
}

function typeById(id: string): ADRTypeDTO | undefined {
  return adrTypes.value.find((tp) => tp.id === id);
}

async function loadData() {
  if (!authStore.accessToken || !props.componentId) return;
  loading.value = true;
  errorMsg.value = "";
  try {
    const [adrRes, typesRes] = await Promise.all([
      apiClient.listADRs(authStore.accessToken, {
        component_id: props.componentId,
        include_descendants: includeDescendants.value,
      }),
      apiClient.listADRTypes(authStore.accessToken),
    ]);
    adrs.value = adrRes.items;
    adrTypes.value = typesRes.items;
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("adr.errors.load");
  } finally {
    loading.value = false;
  }
}

async function saveADR(payload: Partial<ArchitectureDecisionDTO>) {
  if (!authStore.accessToken) return;
  formError.value = "";
  statusMsg.value = "";
  const body = { ...payload, component_id: editing.value?.component_id ?? props.componentId };
  try {
    if (editing.value) {
      await apiClient.updateADR(authStore.accessToken, editing.value.id, body, editing.value.version);
      statusMsg.value = t("adr.updated");
    } else {
      await apiClient.createADR(authStore.accessToken, body);
      statusMsg.value = t("adr.created");
    }
    showForm.value = false;
    await loadData();
  } catch (err) {
    formError.value = err instanceof Error ? err.message : t("adr.errors.save");
  }
}

async function removeADR(adr: ArchitectureDecisionDTO) {
  if (!authStore.accessToken) return;
  if (!(await confirmDelete(`${adr.code} ${adr.title}`))) return;
  errorMsg.value = "";
  statusMsg.value = "";
  try {
    await apiClient.deleteADR(authStore.accessToken, adr.id);
    statusMsg.value = t("adr.deleted");
    await loadData();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("adr.errors.delete");
  }
}

watch(() => props.componentId, loadData);
watch(includeDescendants, loadData);
onMounted(loadData);
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <label class="pc-check">
        <input v-model="includeDescendants" type="checkbox" />
        <span>{{ t("adr.includeDescendants") }}</span>
      </label>
      <span class="pc-toolbar__spacer" />
      <HButton v-if="canWrite" :label="t('adr.newAction')" @click="openCreateForm" />
    </div>

    <p v-if="statusMsg" class="pc-alert pc-alert--ok" role="status">{{ statusMsg }}</p>
    <p v-if="errorMsg" class="pc-alert pc-alert--err" role="alert">{{ errorMsg }}</p>

    <p v-if="loading && adrs.length === 0" class="pc-hint">{{ t("adr.loading") }}</p>

    <div v-else-if="adrs.length === 0" class="pc-empty">
      <p class="pc-empty__title">{{ t("adr.emptyTitle") }}</p>
      <p class="pc-empty__text">{{ t("adr.emptyAsset") }}</p>
    </div>

    <div v-else class="pc-list">
      <div v-for="adr in adrs" :key="adr.id" class="pc-list__item" :class="{ 'is-open': expandedId === adr.id }">
        <div class="asset-adrs__row">
          <button type="button" class="pc-list__row" :aria-expanded="expandedId === adr.id" @click="toggle(adr.id)">
            <svg class="pc-list__chevron" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6" /></svg>
            <span class="pc-list__main">
              <span class="pc-list__code">{{ adr.code }}</span>
              <span class="pc-list__title">{{ adr.title }}</span>
              <HTag :label="t(`adr.statuses.${adr.status}`)" :color="adrStatusColor(adr.status)" />
              <HTag v-if="adr.adr_type_name" :label="adr.adr_type_name" color="neutral" />
              <span v-if="adr.component_id !== componentId && adr.component_name" class="pc-list__meta">
                {{ t("adr.via") }}
                <RouterLink :to="`/inventory/${adr.component_id}`" class="pc-name-link" @click.stop>{{ adr.component_name }}</RouterLink>
              </span>
            </span>
            <span v-if="adr.decision_date" class="pc-list__meta">{{ formatDate(adr.decision_date, locale) }}</span>
          </button>
          <div v-if="canWrite || canDelete" class="pc-row-actions asset-adrs__actions">
            <HIconButton v-if="canWrite" :icon="iconEdit" :label="t('common.edit')" @click="openEditForm(adr)" />
            <HIconButton v-if="canDelete" :icon="iconTrash" :label="t('common.delete')" tone="danger" @click="removeADR(adr)" />
          </div>
        </div>

        <div v-if="expandedId === adr.id" class="pc-list__detail">
          <div class="pc-list__section">
            <h4>{{ t("adr.context") }}</h4>
            <pre class="pc-prose">{{ adr.context }}</pre>
          </div>
          <div class="pc-list__section">
            <h4>{{ t("adr.decision") }}</h4>
            <pre class="pc-prose">{{ adr.decision }}</pre>
          </div>
          <template v-for="sec in typeById(adr.adr_type_id)?.extra_sections ?? []" :key="sec.key">
            <div v-if="adr.extra_sections_data?.[sec.key]" class="pc-list__section">
              <h4>{{ sec.label }}</h4>
              <pre class="pc-prose">{{ adr.extra_sections_data[sec.key] }}</pre>
            </div>
          </template>
          <div v-if="Object.keys(adr.custom_fields_data ?? {}).length > 0" class="pc-chips">
            <span v-for="(val, k) in adr.custom_fields_data" :key="k" class="pc-badge">{{ k }}: {{ val }}</span>
          </div>
        </div>
      </div>
    </div>

    <AdrForm
      v-if="showForm"
      :types="allowedTypes"
      :component-id="componentId"
      :initial="editing"
      :default-deciders="authStore.principal?.displayName ?? ''"
      :error="formError"
      @submit="saveADR"
      @cancel="showForm = false"
    />
  </div>
</template>

<style scoped lang="scss">
.asset-adrs__row {
  display: flex;
  align-items: center;

  .pc-list__row {
    flex: 1;
    min-width: 0;
  }
}

.asset-adrs__actions {
  padding-right: 0.6rem;
}
</style>
