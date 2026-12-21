<script setup lang="ts">
import { OnyxButton, OnyxPageLayout, OnyxTag } from "sit-onyx";
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import {
  apiClient,
  type ADRStatus,
  type ADRTypeDTO,
  type ArchitectureDecisionDTO,
  type ComponentDTO,
} from "@/api/client";
import AdrForm from "@/components/AdrForm.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useAuthStore } from "@/stores/auth";
import { ADR_STATUSES, adrStatusColor } from "@/utils/adr";

const { t } = useI18n();
const authStore = useAuthStore();

const adrs = ref<ArchitectureDecisionDTO[]>([]);
const adrTypes = ref<ADRTypeDTO[]>([]);
const components = ref<ComponentDTO[]>([]);
const searchQuery = ref("");
const activeStatus = ref<ADRStatus | "">("");
const selectedTypeId = ref("");
const loading = ref(false);
const errorMsg = ref("");
const statusMsg = ref("");
const formError = ref("");
const expandedId = ref("");
const showCreate = ref(false);

const canWrite = computed(() => {
  const roles = authStore.principal?.roles ?? [];
  return roles.includes("Contributor") || roles.includes("Architect") || roles.includes("Admin");
});

const filteredAdrs = computed(() => {
  const q = searchQuery.value.trim().toLowerCase();
  return adrs.value.filter((a) => {
    if (activeStatus.value && a.status !== activeStatus.value) return false;
    if (selectedTypeId.value && a.adr_type_id !== selectedTypeId.value) return false;
    if (q) {
      const hay = `${a.code} ${a.title} ${a.component_name ?? ""} ${a.context} ${a.decision} ${a.deciders}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });
});

function statusCount(st: ADRStatus): number {
  return adrs.value.filter((a) => a.status === st).length;
}

function toggle(id: string) {
  expandedId.value = expandedId.value === id ? "" : id;
}

function openCreate() {
  formError.value = "";
  showCreate.value = true;
}

async function loadAll() {
  if (!authStore.accessToken) return;
  loading.value = true;
  errorMsg.value = "";
  try {
    const [adrRes, typesRes, compRes] = await Promise.all([
      apiClient.listADRs(authStore.accessToken, { limit: 200 }),
      apiClient.listADRTypes(authStore.accessToken),
      apiClient.listComponents(authStore.accessToken, { limit: 200 }),
    ]);
    adrs.value = adrRes.items;
    adrTypes.value = typesRes.items;
    components.value = compRes.items;
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("adr.errors.load");
  } finally {
    loading.value = false;
  }
}

async function createADR(payload: Partial<ArchitectureDecisionDTO>) {
  if (!authStore.accessToken) return;
  formError.value = "";
  statusMsg.value = "";
  try {
    await apiClient.createADR(authStore.accessToken, payload);
    showCreate.value = false;
    statusMsg.value = t("adr.created");
    await loadAll();
  } catch (err) {
    formError.value = err instanceof Error ? err.message : t("adr.errors.create");
  }
}

onMounted(loadAll);
</script>

<template>
  <OnyxPageLayout>
    <div class="pc-page">
      <PageHeader :title="t('adr.pageTitle')" :count="adrs.length" :subtitle="t('adr.subtitle')">
        <template #actions>
          <OnyxButton v-if="canWrite" :label="t('adr.newAction')" @click="openCreate" />
        </template>
      </PageHeader>

      <div class="pc-toolbar">
        <div class="pc-search">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
          </svg>
          <input
            v-model="searchQuery"
            type="search"
            :placeholder="t('adr.searchPlaceholder')"
            :aria-label="t('adr.searchPlaceholder')"
          />
        </div>
        <select v-model="selectedTypeId" :aria-label="t('adr.type')">
          <option value="">{{ t("adr.allTypes") }}</option>
          <option v-for="tp in adrTypes" :key="tp.id" :value="tp.id">{{ tp.name }}</option>
        </select>
      </div>

      <div class="pc-chips" role="group" :aria-label="t('adr.status')">
        <button
          v-for="st in ADR_STATUSES"
          :key="st"
          type="button"
          class="pc-chip"
          :class="{ 'is-active': activeStatus === st }"
          :aria-pressed="activeStatus === st"
          @click="activeStatus = activeStatus === st ? '' : st"
        >
          {{ t(`adr.statuses.${st}`) }}
          <span class="pc-chip__count">{{ statusCount(st) }}</span>
        </button>
      </div>

      <p v-if="statusMsg" class="pc-alert pc-alert--ok" role="status">{{ statusMsg }}</p>
      <p v-if="errorMsg" class="pc-alert pc-alert--err" role="alert">{{ errorMsg }}</p>

      <p v-if="loading && adrs.length === 0" class="pc-hint">{{ t("adr.loading") }}</p>

      <div v-else-if="filteredAdrs.length === 0" class="pc-empty">
        <span class="pc-empty__icon" aria-hidden="true">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round">
            <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" />
            <polyline points="14 2 14 8 20 8" />
          </svg>
        </span>
        <p class="pc-empty__title">{{ t("adr.emptyTitle") }}</p>
        <p class="pc-empty__text">{{ t("adr.emptyText") }}</p>
        <OnyxButton v-if="canWrite && adrs.length === 0" :label="t('adr.newAction')" @click="openCreate" />
      </div>

      <div v-else class="pc-list">
        <div v-for="adr in filteredAdrs" :key="adr.id" class="pc-list__item" :class="{ 'is-open': expandedId === adr.id }">
          <button type="button" class="pc-list__row" :aria-expanded="expandedId === adr.id" @click="toggle(adr.id)">
            <svg class="pc-list__chevron" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6" /></svg>
            <span class="pc-list__main">
              <span class="pc-list__code">{{ adr.code }}</span>
              <span class="pc-list__title">{{ adr.title }}</span>
              <OnyxTag :label="t(`adr.statuses.${adr.status}`)" :color="adrStatusColor(adr.status)" />
              <OnyxTag v-if="adr.adr_type_name" :label="adr.adr_type_name" color="neutral" />
            </span>
            <span class="pc-list__meta">
              <RouterLink :to="`/inventory/${adr.component_id}`" class="pc-name-link" @click.stop>
                {{ adr.component_name || adr.component_id }}
              </RouterLink>
              <span v-if="adr.decision_date">· {{ adr.decision_date }}</span>
            </span>
          </button>

          <div v-if="expandedId === adr.id" class="pc-list__detail">
            <div class="pc-list__section">
              <h4>{{ t("adr.context") }}</h4>
              <pre class="pc-prose">{{ adr.context }}</pre>
            </div>
            <div class="pc-list__section">
              <h4>{{ t("adr.decision") }}</h4>
              <pre class="pc-prose">{{ adr.decision }}</pre>
            </div>
            <template v-for="(val, key) in adr.extra_sections_data" :key="key">
              <div v-if="val" class="pc-list__section">
                <h4>{{ key }}</h4>
                <pre class="pc-prose">{{ val }}</pre>
              </div>
            </template>
            <p v-if="adr.deciders" class="pc-hint">{{ t("adr.deciders") }}: {{ adr.deciders }}</p>
          </div>
        </div>
      </div>
    </div>

    <AdrForm
      v-if="showCreate"
      :types="adrTypes"
      :components="components"
      :default-deciders="authStore.principal?.displayName ?? ''"
      :error="formError"
      @submit="createADR"
      @cancel="showCreate = false"
    />
  </OnyxPageLayout>
</template>
