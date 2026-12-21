<script setup lang="ts">
import {
  OnyxButton,
  OnyxCard,
  OnyxHeadline,
  OnyxInput,
  OnyxLink,
  OnyxPageLayout,
  OnyxTab,
  OnyxTable,
  OnyxTabs,
  OnyxTag,
} from "sit-onyx";
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import {
  apiClient,
  type AttributeDefinitionDTO,
  type AttributeSetDTO,
  type ComponentDTO,
  type ComponentVersionDTO,
  type ElementTypeDTO,
  type ImpactAnalysisDTO,
  type LifecyclePhase,
  type MetaRelationType,
  type RelationDTO,
  type SubscriptionDTO,
  type SubscriptionRole,
  type UserSummaryDTO,
} from "@/api/client";
import ComponentBomManager from "@/components/ComponentBomManager.vue";
import DynamicAttributesForm from "@/components/DynamicAttributesForm.vue";
import AssetAdrsPanel from "@/components/AssetAdrsPanel.vue";
import EntityRelationsManager from "@/components/EntityRelationsManager.vue";
import { useAuthStore } from "@/stores/auth";

const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const authStore = useAuthStore();

const activeTab = ref("overview");
const component = ref<ComponentDTO | null>(null);
const elementTypes = ref<ElementTypeDTO[]>([]);
const metaRelationTypes = ref<MetaRelationType[]>([]);
const attributeDefs = ref<AttributeDefinitionDTO[]>([]);
const attributeSets = ref<AttributeSetDTO[]>([]);
const relations = ref<RelationDTO[]>([]);
const subscriptions = ref<SubscriptionDTO[]>([]);
const users = ref<UserSummaryDTO[]>([]);
const newSubUserId = ref("");
const newSubRole = ref<SubscriptionRole>("Responsible");
const versions = ref<ComponentVersionDTO[]>([]);
const impact = ref<ImpactAnalysisDTO | null>(null);
const impactDepth = ref(2);
const statusMessage = ref("");
const errorMessage = ref("");

const editName = ref("");
const editElementTypeId = ref("");
const editDescription = ref("");
const editLifecycle = ref<LifecyclePhase>("Active");
const editOwnerUserId = ref<string | null>(null);
const ownerSearchQuery = ref("");
const ownerSearchResults = ref<UserSummaryDTO[]>([]);
const editAttributes = ref<Record<string, unknown>>({});
const changeReason = ref("");

const QUALITY_SEAL_TYPES = new Set([
  "Capability",
  "Product",
  "Application",
  "SoftwareComponent",
  "MicroComponent",
  "Domain",
  "Team",
  "DataObject",
  "Service",
  "BusinessFunction",
]);
const isQualitySealEligible = computed(() =>
  component.value ? QUALITY_SEAL_TYPES.has(component.value.type) : false,
);
const canConfirmQualitySeal = computed(() => {
  if (!component.value || !isQualitySealEligible.value || !component.value.owner_user_id) return false;
  const uid = authStore.principal?.user_id;
  const isAdmin = authStore.principal?.roles.includes("Admin") ?? false;
  return isAdmin || component.value.owner_user_id === uid;
});
const selectedOwnerLabel = computed(() => {
  if (!editOwnerUserId.value) return "";
  const found =
    users.value.find((u) => u.id === editOwnerUserId.value) ??
    ownerSearchResults.value.find((u) => u.id === editOwnerUserId.value);
  if (found) return `${found.display_name} (${found.email})`;
  if (component.value?.owner_user && component.value.owner_user.id === editOwnerUserId.value) {
    return `${component.value.owner_user.display_name} (${component.value.owner_user.email})`;
  }
  return editOwnerUserId.value;
});

const availableElementTypes = computed(() =>
  component.value ? elementTypes.value.filter((et) => et.meta_type_key === component.value?.type) : [],
);

const activeElementTypeLabel = computed(() => {
  const id = editElementTypeId.value || component.value?.element_type_id;
  return elementTypes.value.find((et) => et.id === id)?.label ?? "";
});

async function loadImpact() {
  const id = String(route.params.id);
  if (!authStore.accessToken || !id) return;
  try {
    impact.value = await apiClient.getImpactAnalysis(authStore.accessToken, id, impactDepth.value);
  } catch {
    impact.value = null;
  }
}

async function loadAll() {
  const id = String(route.params.id);
  if (!authStore.accessToken || !id) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    const [mm, detail, history, imp, subRes, userRes] = await Promise.all([
      apiClient.getMetaModel(authStore.accessToken),
      apiClient.getComponent(authStore.accessToken, id),
      apiClient.listComponentVersions(authStore.accessToken, id),
      apiClient.getImpactAnalysis(authStore.accessToken, id, impactDepth.value),
      apiClient.listSubscriptions(authStore.accessToken, { component_id: id }),
      apiClient.listUsers(authStore.accessToken),
    ]);
    elementTypes.value = mm.element_types;
    metaRelationTypes.value = mm.relation_types;
    attributeDefs.value = mm.attributes;
    attributeSets.value = mm.attribute_sets;
    component.value = detail.component;
    relations.value = detail.relations;
    subscriptions.value = subRes.items;
    users.value = userRes.items;
    if (!newSubUserId.value && userRes.items.length > 0) {
      newSubUserId.value = userRes.items[0].id;
    }
    versions.value = history.items;
    impact.value = imp;

    editName.value = detail.component.name;
    editElementTypeId.value = detail.component.element_type_id ?? "";
    editDescription.value = detail.component.description;
    editLifecycle.value = detail.component.lifecycle_phase;
    editOwnerUserId.value = detail.component.owner_user_id ?? null;
    ownerSearchResults.value = userRes.items;
    editAttributes.value = { ...(detail.component.attributes ?? {}) };
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to load Fact Sheet";
  }
}

async function handleSave() {
  if (!authStore.accessToken || !component.value) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    const updated = await apiClient.updateComponent(
      authStore.accessToken,
      component.value.id,
      component.value.version,
      {
        element_type_id: editElementTypeId.value || undefined,
        name: editName.value.trim(),
        description: editDescription.value.trim(),
        lifecycle_phase: editLifecycle.value,
        owner_user_id: editOwnerUserId.value,
        tags: component.value.tags,
        attributes: editAttributes.value,
        change_reason: changeReason.value.trim() || "updated via UI",
      },
    );
    component.value = updated;
    changeReason.value = "";
    statusMessage.value = t("detail.savedStatus", { version: updated.version });
    const history = await apiClient.listComponentVersions(authStore.accessToken, updated.id);
    versions.value = history.items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to update Fact Sheet";
  }
}

async function searchOwners() {
  if (!authStore.accessToken) return;
  try {
    const res = await apiClient.listUsers(authStore.accessToken, ownerSearchQuery.value, 25);
    ownerSearchResults.value = res.items;
  } catch {
    // ignore
  }
}

async function handleConfirmQualitySeal() {
  if (!authStore.accessToken || !component.value) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    const updated = await apiClient.confirmQualitySeal(authStore.accessToken, component.value.id);
    component.value = updated;
    statusMessage.value = t("detail.qualitySealConfirmedMsg");
    const history = await apiClient.listComponentVersions(authStore.accessToken, updated.id);
    versions.value = history.items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to confirm Quality Seal";
  }
}

function qualitySealTagColor(): "success" | "warning" | "danger" | "neutral" {
  if (!component.value?.quality_seal_status) return "neutral";
  if (component.value.quality_seal_expiring_soon) return "warning";
  switch (component.value.quality_seal_status) {
    case "valid":
      return "success";
    case "broken":
      return "danger";
    default:
      return "neutral";
  }
}

function qualitySealTagLabel(): string {
  if (!component.value?.quality_seal_status) return t("detail.qualitySealUnverified");
  if (component.value.quality_seal_expiring_soon) return t("detail.qualitySealExpiringSoon");
  switch (component.value.quality_seal_status) {
    case "valid":
      return t("detail.qualitySealValid");
    case "broken":
      return t("detail.qualitySealBroken");
    default:
      return t("detail.qualitySealUnverified");
  }
}

async function handleAddSubscription() {
  if (!authStore.accessToken || !component.value || !newSubUserId.value) return;
  errorMessage.value = "";
  try {
    await apiClient.createSubscription(authStore.accessToken, {
      component_id: component.value.id,
      user_id: newSubUserId.value,
      role: newSubRole.value,
    });
    const subRes = await apiClient.listSubscriptions(authStore.accessToken, {
      component_id: component.value.id,
    });
    subscriptions.value = subRes.items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to add subscription";
  }
}

async function handleDeleteSubscription(subId: string) {
  if (!authStore.accessToken || !component.value) return;
  try {
    await apiClient.deleteSubscription(authStore.accessToken, subId);
    subscriptions.value = subscriptions.value.filter((s) => s.id !== subId);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to remove subscription";
  }
}

watch(
  () => route.params.id,
  () => {
    void loadAll();
  },
);

onMounted(loadAll);
</script>

<template>
  <OnyxPageLayout>
    <div v-if="component" class="detail">
      <div class="detail__header">
        <div>
          <OnyxHeadline is="h1">{{ component.name }}</OnyxHeadline>
          <div class="detail__badges">
            <OnyxTag :label="component.type" color="neutral" />
            <OnyxTag v-if="activeElementTypeLabel" :label="activeElementTypeLabel" color="warning" />
            <OnyxTag :label="component.lifecycle_phase" color="info" />
            <OnyxTag :label="`v${component.version}`" color="success" />
          </div>
        </div>
        <OnyxButton :label="t('detail.backToInventory')" mode="outline" @click="router.push('/inventory')" />
      </div>

      <p v-if="statusMessage" class="detail__status">{{ statusMessage }}</p>
      <p v-if="errorMessage" class="detail__error">{{ errorMessage }}</p>

      <OnyxTabs v-model="activeTab" :label="t('detail.tabsLabel')">
        <OnyxTab value="overview" :label="t('detail.tabOverview')">
          <OnyxCard v-if="isQualitySealEligible" class="detail__seal-card">
            <div class="detail__seal-header">
              <div class="detail__seal-title-row">
                <strong>{{ t("detail.qualitySealTitle") }}</strong>
                <OnyxTag :label="qualitySealTagLabel()" :color="qualitySealTagColor()" />
              </div>
              <OnyxButton
                :label="t('detail.qualitySealConfirmAction')"
                :disabled="!canConfirmQualitySeal"
                @click="handleConfirmQualitySeal"
              />
            </div>
            <div class="detail__seal-meta">
              <span v-if="component.quality_seal_effective_interval_days">
                {{ t("detail.qualitySealIntervalLabel") }}:
                {{ t("detail.qualitySealIntervalDays", { days: component.quality_seal_effective_interval_days }) }}
              </span>
              <span v-if="component.quality_seal_confirmed_at">
                {{ t("detail.qualitySealLastConfirmed") }}:
                {{ new Date(component.quality_seal_confirmed_at).toLocaleDateString(locale) }}
                <template v-if="component.quality_seal_confirmed_by_user">
                  ({{ component.quality_seal_confirmed_by_user.display_name }})
                </template>
              </span>
              <span v-if="component.quality_seal_expires_at">
                {{ t("detail.qualitySealExpiresAt") }}:
                {{ new Date(component.quality_seal_expires_at).toLocaleDateString(locale) }}
              </span>
            </div>
            <p v-if="!component.owner_user_id" class="detail__seal-hint">
              {{ t("detail.qualitySealAssignOwnerHint") }}
            </p>
            <p v-else-if="!canConfirmQualitySeal" class="detail__seal-hint">
              {{ t("detail.qualitySealOwnerOnlyHint") }}
            </p>
          </OnyxCard>

          <OnyxCard>
            <form class="detail__form" @submit.prevent="handleSave">
              <OnyxInput v-model="editName" :label="t('detail.nameLabel')" required />
              <label v-if="availableElementTypes.length > 0" class="detail__select-wrap">
                <span>{{ t("admin.tabElementTypes") }} *</span>
                <select v-model="editElementTypeId" required class="detail__select">
                  <option v-for="et in availableElementTypes" :key="et.id" :value="et.id">
                    {{ et.label }}
                  </option>
                </select>
              </label>
              <OnyxInput v-model="editDescription" :label="t('detail.descriptionLabel')" />
              <div class="detail__select-wrap">
                <span>{{ t("detail.ownerLabel") }}</span>
                <div class="detail__owner-row">
                  <OnyxInput
                    v-model="ownerSearchQuery"
                    :label="t('detail.ownerLabel')"
                    hide-label
                    :placeholder="t('detail.ownerSearchPlaceholder')"
                    @update:model-value="searchOwners"
                  />
                  <select v-model="editOwnerUserId" class="detail__select">
                    <option :value="null">{{ t("detail.ownerNone") }}</option>
                    <option v-for="u in ownerSearchResults" :key="u.id" :value="u.id">
                      {{ u.display_name }} ({{ u.email }})
                    </option>
                  </select>
                  <OnyxButton
                    v-if="editOwnerUserId"
                    :label="t('detail.ownerClear')"
                    mode="plain"
                    density="compact"
                    @click="editOwnerUserId = null"
                  />
                </div>
                <small v-if="selectedOwnerLabel" class="detail__owner-selected">{{ selectedOwnerLabel }}</small>
              </div>
              <label class="detail__select-wrap">
                <span>{{ t("detail.lifecycleLabel") }}</span>
                <select v-model="editLifecycle" class="detail__select">
                  <option value="Plan">Plan</option>
                  <option value="PhaseIn">PhaseIn</option>
                  <option value="Active">Active</option>
                  <option value="PhaseOut">PhaseOut</option>
                  <option value="EndOfLife">EndOfLife</option>
                </select>
              </label>
              <DynamicAttributesForm
                v-model="editAttributes"
                :meta-type="component.type"
                :element-type-id="editElementTypeId || undefined"
                :definitions="attributeDefs"
                :attribute-sets="attributeSets"
              />
              <OnyxInput
                v-model="changeReason"
                :label="t('detail.changeReasonLabel')"
                :placeholder="t('detail.changeReasonPlaceholder')"
              />
              <div>
                <OnyxButton :label="t('detail.saveAction')" type="submit" />
              </div>
            </form>
          </OnyxCard>
        </OnyxTab>

        <OnyxTab value="relations" :label="t('detail.tabRelations', { count: relations.length })">
          <EntityRelationsManager
            :component="component"
            :relations="relations"
            :meta-relation-types="metaRelationTypes"
            :element-types="elementTypes"
            @changed="loadAll"
          />
        </OnyxTab>

        <OnyxTab value="adrs" label="ADRs">
          <AssetAdrsPanel :component-id="component.id" :component-type="component.type" />
        </OnyxTab>

        <OnyxTab value="versions" :label="t('detail.tabVersions', { count: versions.length })">
          <OnyxTable striped>
            <template #head>
              <tr>
                <th>{{ t("detail.colVersion") }}</th>
                <th>{{ t("detail.colChangedBy") }}</th>
                <th>{{ t("detail.colReason") }}</th>
                <th>{{ t("detail.colTimestamp") }}</th>
                <th>{{ t("detail.colSnapshot") }}</th>
              </tr>
            </template>
            <tr v-for="ver in versions" :key="ver.version">
              <td><strong>v{{ ver.version }}</strong></td>
              <td>{{ ver.changed_by }}</td>
              <td>{{ ver.change_reason }}</td>
              <td>{{ new Date(ver.changed_at).toLocaleString(locale) }}</td>
              <td>{{ ver.snapshot.name }} ({{ ver.snapshot.lifecycle_phase }})</td>
            </tr>
          </OnyxTable>
        </OnyxTab>

        <OnyxTab value="impact" :label="t('impact.tabTitle')">
          <div class="detail__impact">
            <label class="detail__select-wrap">
              <span>{{ t("impact.depthLabel") }}</span>
              <select v-model.number="impactDepth" class="detail__select" @change="loadImpact">
                <option :value="1">1</option>
                <option :value="2">2</option>
                <option :value="3">3</option>
                <option :value="4">4</option>
                <option :value="5">5</option>
              </select>
            </label>

            <OnyxTable v-if="impact" striped>
              <template #headline>
                <OnyxHeadline is="h3">{{ t("impact.upstreamTitle", { count: impact.upstream.length }) }}</OnyxHeadline>
              </template>
              <template #head>
                <tr>
                  <th>{{ t("impact.colComponent") }}</th>
                  <th>{{ t("impact.colType") }}</th>
                  <th>{{ t("impact.colHop") }}</th>
                  <th>{{ t("impact.colRelation") }}</th>
                </tr>
              </template>
              <tr v-for="item in impact.upstream" :key="`up-${item.component_id}`">
                <td><OnyxLink :href="`/inventory/${item.component_id}`">{{ item.name }}</OnyxLink></td>
                <td><OnyxTag :label="item.type" color="neutral" density="compact" /></td>
                <td>Hop {{ item.hop }}</td>
                <td>{{ item.relation_type }}</td>
              </tr>
            </OnyxTable>

            <OnyxTable v-if="impact" striped>
              <template #headline>
                <OnyxHeadline is="h3">{{ t("impact.downstreamTitle", { count: impact.downstream.length }) }}</OnyxHeadline>
              </template>
              <template #head>
                <tr>
                  <th>{{ t("impact.colComponent") }}</th>
                  <th>{{ t("impact.colType") }}</th>
                  <th>{{ t("impact.colHop") }}</th>
                  <th>{{ t("impact.colRelation") }}</th>
                </tr>
              </template>
              <tr v-for="item in impact.downstream" :key="`down-${item.component_id}`">
                <td><OnyxLink :href="`/inventory/${item.component_id}`">{{ item.name }}</OnyxLink></td>
                <td><OnyxTag :label="item.type" color="neutral" density="compact" /></td>
                <td>Hop {{ item.hop }}</td>
                <td>{{ item.relation_type }}</td>
              </tr>
            </OnyxTable>
          </div>
        </OnyxTab>
        <OnyxTab value="subscriptions" :label="t('subscriptions.tabTitle', { count: subscriptions.length })">
          <div class="detail__impact">
            <OnyxCard>
              <form class="detail__sub-form" @submit.prevent="handleAddSubscription">
                <label class="detail__select-wrap">
                  <span>{{ t("subscriptions.userLabel") }}</span>
                  <select v-model="newSubUserId" required class="detail__select">
                    <option v-for="u in users" :key="u.id" :value="u.id">
                      {{ u.display_name }} ({{ u.email }})
                    </option>
                  </select>
                </label>
                <label class="detail__select-wrap">
                  <span>{{ t("subscriptions.roleLabel") }}</span>
                  <select v-model="newSubRole" required class="detail__select">
                    <option value="Responsible">Responsible</option>
                    <option value="Accountable">Accountable</option>
                    <option value="Observer">Observer</option>
                  </select>
                </label>
                <OnyxButton :label="t('subscriptions.addAction')" type="submit" />
              </form>
            </OnyxCard>

            <OnyxTable striped>
              <template #head>
                <tr>
                  <th>{{ t("subscriptions.userLabel") }}</th>
                  <th>{{ t("login.email") }}</th>
                  <th>{{ t("subscriptions.roleLabel") }}</th>
                  <th>{{ t("admin.colActions") }}</th>
                </tr>
              </template>
              <tr v-for="sub in subscriptions" :key="sub.id">
                <td><strong>{{ sub.user_display_name || sub.user_email }}</strong></td>
                <td>{{ sub.user_email }}</td>
                <td>
                  <OnyxTag
                    :label="sub.role"
                    :color="sub.role === 'Accountable' ? 'warning' : sub.role === 'Responsible' ? 'info' : 'neutral'"
                  />
                </td>
                <td>
                  <OnyxButton
                    :label="t('admin.delete')"
                    color="danger"
                    mode="outline"
                    density="compact"
                    @click="handleDeleteSubscription(sub.id)"
                  />
                </td>
              </tr>
            </OnyxTable>
          </div>
        </OnyxTab>

        <OnyxTab
          v-if="['Application', 'SoftwareComponent', 'MicroComponent'].includes(component.type)"
          value="bom"
          :label="t('bom.tabTitle')"
        >
          <ComponentBomManager :component-id="component.id" />
        </OnyxTab>
      </OnyxTabs>
    </div>

    <p v-else-if="errorMessage" class="detail__error">{{ errorMessage }}</p>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.detail {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-lg);

  &__header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: var(--onyx-spacing-md);
  }

  &__badges {
    display: flex;
    gap: var(--onyx-spacing-2xs);
    margin-top: var(--onyx-spacing-2xs);
  }

  &__relation-cell {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-2xs);
    flex-wrap: wrap;
  }

  &__form {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-md);
    max-width: 36rem;
  }

  &__select-wrap {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-3xs);
    font-size: 0.875rem;
  }

  &__select {
    height: 2.5rem;
    padding: 0 var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &__status {
    color: var(--onyx-color-text-icons-success-intense);
    margin: 0;
  }

  &__impact {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-md);
  }

  &__sub-form {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--onyx-spacing-md);
  }

  &__error {
    color: var(--onyx-color-text-icons-danger-intense);
    margin: 0;
  }
}
.detail__seal-card {
  margin-bottom: var(--onyx-spacing-md);
}

.detail__seal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--onyx-spacing-md);
  flex-wrap: wrap;
}

.detail__seal-title-row {
  display: flex;
  align-items: center;
  gap: var(--onyx-spacing-sm);
}

.detail__seal-meta {
  display: flex;
  flex-wrap: wrap;
  gap: var(--onyx-spacing-md);
  margin-top: var(--onyx-spacing-sm);
  font-size: 0.875rem;
  color: var(--onyx-color-text-icons-neutral-medium);
}

.detail__seal-hint {
  margin-top: var(--onyx-spacing-xs);
  font-size: 0.85rem;
  color: var(--onyx-color-text-icons-warning-intense);
}

.detail__owner-row {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: var(--onyx-spacing-sm);
  align-items: center;
}

.detail__owner-selected {
  color: var(--onyx-color-text-icons-neutral-medium);
}
</style>
