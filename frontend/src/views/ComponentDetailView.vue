<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HInput, HTab, HTable, HTabs, HTag } from "@/components/ui";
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
import { getSmartRelationLabel } from "@/arm/relationLabels";
import ComponentBomManager from "@/components/ComponentBomManager.vue";
import DynamicAttributesForm from "@/components/DynamicAttributesForm.vue";
import AssetAdrsPanel from "@/components/AssetAdrsPanel.vue";
import EntityRelationsManager from "@/components/EntityRelationsManager.vue";
import TeamMembersPanel from "@/components/organization/TeamMembersPanel.vue";
import PageHeader from "@/components/PageHeader.vue";
import { useUserLabel } from "@/composables/useUserLabel";
import { orgApi, type RefDTO } from "@/api/organization";
import { useAuthStore } from "@/stores/auth";
import { formatDate } from "@/utils/format";
import { LIFECYCLE_PHASES, lifecycleColor } from "@/utils/lifecycle";
import { confirmDelete } from "@/composables/confirmDelete";
import { useUnsavedChanges } from "@/composables/useUnsavedChanges";

const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();

const authStore = useAuthStore();
const userLabel = useUserLabel();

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
const editOwnerTeamId = ref("");
const teams = ref<RefDTO[]>([]);
const ownerSearchQuery = ref("");
const ownerSearchResults = ref<UserSummaryDTO[]>([]);
const editAttributes = ref<Record<string, unknown>>({});
const changeReason = ref("");

const formState = computed(() =>
  JSON.stringify([
    editName.value,
    editElementTypeId.value,
    editDescription.value,
    editLifecycle.value,
    editOwnerUserId.value,
    editOwnerTeamId.value,
    editAttributes.value,
    changeReason.value,
  ]),
);
const savedState = ref("");
const isDirty = computed(() => component.value !== null && formState.value !== savedState.value);
useUnsavedChanges(isDirty);

const hasBom = computed(() =>
  ["Application", "SoftwareComponent", "MicroComponent"].includes(component.value?.type ?? ""),
);

const isTeam = computed(() => component.value?.type === "Team");

/** The open tab is part of the URL, so it survives a reload and can be linked. */
const activeTab = computed({
  get() {
    const tab = String(route.query.tab ?? "");
    const tabs = ["relations", "adrs", "impact", "subscriptions", "versions", ...(hasBom.value ? ["bom"] : []), ...(isTeam.value ? ["members"] : [])];
    return tabs.includes(tab) ? tab : "overview";
  },
  set(tab: string) {
    void router.replace({ query: { ...route.query, tab: tab === "overview" ? undefined : tab } });
  },
});

const SUBSCRIPTION_ROLES: SubscriptionRole[] = ["Responsible", "Accountable", "Observer"];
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
  const uid = authStore.principal?.userId;
  return authStore.isAdmin || (authStore.canEdit && component.value.owner_user_id === uid);
});
const selectedOwnerLabel = computed(() => {
  if (!editOwnerUserId.value) return "";
  const found =
    users.value.find((u) => u.id === editOwnerUserId.value) ??
    ownerSearchResults.value.find((u) => u.id === editOwnerUserId.value);
  if (found) return `${found.display_name} (${found.email})`;
  if (component.value?.owner_user && component.value.owner_user.id === editOwnerUserId.value) {
    const owner = component.value.owner_user;
    return userLabel(`${owner.display_name} (${owner.email})`, owner.inactive);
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

function initials(label: string): string {
  const parts = label.replace(/\(.*\)/, "").trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  return parts.length > 1 ? `${parts[0][0]}${parts[1][0]}`.toUpperCase() : parts[0].slice(0, 2).toUpperCase();
}

function pickOwner(u: UserSummaryDTO) {
  if (!ownerSearchResults.value.some((x) => x.id === u.id)) ownerSearchResults.value.push(u);
  editOwnerUserId.value = u.id;
  ownerSearchQuery.value = "";
}

function setImpactDepth(depth: number) {
  impactDepth.value = depth;
  void loadImpact();
}

async function loadImpact() {
  const id = String(route.params.id);
  if (!authStore.accessToken || !id) return;
  try {
    impact.value = await apiClient.getImpactAnalysis(authStore.accessToken, id, impactDepth.value);
  } catch {
    impact.value = null;
  }
}

function resetForm(source: ComponentDTO) {
  editName.value = source.name;
  editElementTypeId.value = source.element_type_id ?? "";
  editDescription.value = source.description;
  editLifecycle.value = source.lifecycle_phase;
  editOwnerUserId.value = source.owner_user_id ?? null;
  editOwnerTeamId.value = source.owner_team_id ?? "";
  editAttributes.value = { ...(source.attributes ?? {}) };
  changeReason.value = "";
  savedState.value = formState.value;
}

/** After relation changes: leaves the master data form alone, it may hold unsaved input. */
async function reloadRelations() {
  if (!authStore.accessToken || !component.value) return;
  try {
    const detail = await apiClient.getComponent(authStore.accessToken, component.value.id);
    relations.value = detail.relations;
    await loadImpact();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("detail.errors.load");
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

    ownerSearchResults.value = userRes.items;
    resetForm(detail.component);
    if (detail.component.type === "Product") teams.value = (await orgApi.listTeams(authStore.accessToken)).items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("detail.errors.load");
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
        parent_id: component.value.parent_id,
        lifecycle_dates: component.value.lifecycle_dates,
        owner_team_id: editOwnerTeamId.value || null,
        owner_user_id: editOwnerUserId.value,
        tags: component.value.tags,
        attributes: editAttributes.value,
        change_reason: changeReason.value.trim() || "updated via UI",
      },
    );
    component.value = updated;
    resetForm(updated);
    statusMessage.value = t("detail.savedStatus", { version: updated.version });
    const history = await apiClient.listComponentVersions(authStore.accessToken, updated.id);
    versions.value = history.items;
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("detail.errors.save");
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
    errorMessage.value = err instanceof Error ? err.message : t("detail.errors.seal");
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
    errorMessage.value = err instanceof Error ? err.message : t("detail.errors.subAdd");
  }
}

async function handleDeleteSubscription(sub: SubscriptionDTO) {
  if (!authStore.accessToken || !component.value) return;
  if (!(await confirmDelete(`${sub.user_display_name || sub.user_email} (${t(`roles.${sub.role}`)})`))) return;
  try {
    await apiClient.deleteSubscription(authStore.accessToken, sub.id);
    subscriptions.value = subscriptions.value.filter((s) => s.id !== sub.id);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("detail.errors.subRemove");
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
  <div v-if="component" class="pc-page detail">
    <PageHeader :title="component.name" :subtitle="component.description || undefined">
      <template #crumbs>
        <RouterLink to="/inventory">{{ t("nav.inventory") }}</RouterLink>
        <span aria-hidden="true">/</span>
        <RouterLink :to="{ path: '/inventory', query: { type: component.type } }">{{ component.type }}</RouterLink>
      </template>
      <template #meta>
        <HTag :label="component.type" color="neutral" />
        <HTag v-if="activeElementTypeLabel" :label="activeElementTypeLabel" color="neutral" />
        <HTag :label="t(`lifecycle.${component.lifecycle_phase}`)" :color="lifecycleColor(component.lifecycle_phase)" />
        <HTag
          v-if="isQualitySealEligible"
          :label="`${t('detail.qualitySealTitle')}: ${qualitySealTagLabel()}`"
          :color="qualitySealTagColor()"
        />
        <span class="pc-badge">v{{ component.version }}</span>
      </template>
    </PageHeader>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok" role="status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

    <HTabs v-model="activeTab" :label="t('detail.tabsLabel')">
      <HTab value="overview" :label="t('detail.tabOverview')">
        <div class="detail__overview">
          <form class="pc-section detail__form" @submit.prevent="handleSave">
            <div class="pc-section__head">
              <h2 class="pc-section__title">{{ t("detail.masterData") }}</h2>
            </div>

            <fieldset class="detail__fields" :disabled="!authStore.canEdit">
              <div class="pc-field-row">
                <HInput v-model="editName" :label="t('detail.nameLabel')" required />
                <label v-if="availableElementTypes.length > 0" class="pc-field">
                  <span>{{ t("admin.tabElementTypes") }} <span class="detail__req">*</span></span>
                  <select v-model="editElementTypeId" required>
                    <option v-for="et in availableElementTypes" :key="et.id" :value="et.id">
                      {{ et.label }}
                    </option>
                  </select>
                </label>
              </div>

              <HInput v-model="editDescription" :label="t('detail.descriptionLabel')" />

              <div class="pc-field-row">
                <label class="pc-field">
                  <span>{{ t("detail.lifecycleLabel") }}</span>
                  <select v-model="editLifecycle">
                    <option v-for="lc in LIFECYCLE_PHASES" :key="lc" :value="lc">{{ t(`lifecycle.${lc}`) }}</option>
                  </select>
                </label>

                <div class="pc-field">
                  <span class="pc-field-label">{{ t("detail.ownerLabel") }}</span>
                  <div v-if="editOwnerUserId" class="detail__owner-chip">
                    <span class="detail__avatar" aria-hidden="true">{{ initials(selectedOwnerLabel) }}</span>
                    <span class="detail__owner-name">{{ selectedOwnerLabel }}</span>
                    <button
                      v-if="authStore.canEdit"
                      type="button"
                      class="pc-icon-btn pc-icon-btn--ghost"
                      :title="t('detail.ownerClear')"
                      :aria-label="t('detail.ownerClear')"
                      @click="editOwnerUserId = null"
                    >
                      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
                    </button>
                  </div>
                  <p v-else-if="!authStore.canEdit" class="pc-hint">{{ t("detail.ownerNone") }}</p>
                  <div v-else class="detail__owner-search">
                    <div class="pc-search detail__owner-input">
                      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                        <circle cx="11" cy="11" r="8" />
                        <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
                      </svg>
                      <input
                        v-model="ownerSearchQuery"
                        type="search"
                        :placeholder="t('detail.ownerSearchPlaceholder')"
                        :aria-label="t('detail.ownerLabel')"
                        @input="searchOwners"
                      />
                    </div>
                    <ul v-if="ownerSearchQuery && ownerSearchResults.length > 0" class="detail__owner-results" role="listbox">
                      <li v-for="u in ownerSearchResults" :key="u.id">
                        <button type="button" class="detail__owner-option" @click="pickOwner(u)">
                          <span class="detail__avatar" aria-hidden="true">{{ initials(u.display_name) }}</span>
                          <span>
                            <strong>{{ u.display_name }}</strong>
                            <small>{{ u.email }}</small>
                            <small v-if="!u.can_confirm_seal">{{ t("detail.ownerCannotConfirm") }}</small>
                          </span>
                        </button>
                      </li>
                    </ul>
                    <p v-else class="pc-hint">{{ t("detail.ownerNone") }}</p>
                  </div>
                </div>
              </div>

              <label v-if="component.type === 'Product'" class="pc-field">
                <span>{{ t("inventory.colOwnerTeam") }}</span>
                <select v-model="editOwnerTeamId">
                  <option value="">{{ t("org.notSet") }}</option>
                  <option v-if="editOwnerTeamId && !teams.some((team) => team.id === editOwnerTeamId)" :value="editOwnerTeamId">
                    {{ component.owner_team_name || t("org.deletedTeam") }}
                  </option>
                  <option v-for="team in teams" :key="team.id" :value="team.id">{{ team.name }}</option>
                </select>
              </label>

              <DynamicAttributesForm
                v-model="editAttributes"
                :meta-type="component.type"
                :element-type-id="editElementTypeId || undefined"
                :definitions="attributeDefs"
                :attribute-sets="attributeSets"
              />

            </fieldset>

            <div v-if="authStore.canEdit" class="detail__save-bar">
              <HInput
                v-model="changeReason"
                class="detail__reason"
                :label="t('detail.changeReasonLabel')"
                :placeholder="t('detail.changeReasonPlaceholder')"
              />
              <span v-if="isDirty" class="detail__dirty" role="status">{{ t("detail.unsaved") }}</span>
              <HButton :label="t('detail.saveAction')" type="submit" :disabled="!isDirty" />
            </div>
          </form>

          <aside class="detail__aside">
            <section v-if="isQualitySealEligible" class="pc-section detail__seal">
              <div class="pc-section__head">
                <h2 class="pc-section__title">{{ t("detail.qualitySealTitle") }}</h2>
                <HTag :label="qualitySealTagLabel()" :color="qualitySealTagColor()" />
              </div>
              <dl class="pc-kv">
                <template v-if="component.quality_seal_effective_interval_days">
                  <dt>{{ t("detail.qualitySealIntervalLabel") }}</dt>
                  <dd>{{ t("detail.qualitySealIntervalDays", { days: component.quality_seal_effective_interval_days }) }}</dd>
                </template>
                <template v-if="component.quality_seal_confirmed_at">
                  <dt>{{ t("detail.qualitySealLastConfirmed") }}</dt>
                  <dd>
                    {{ formatDate(component.quality_seal_confirmed_at, locale) }}
                    <span v-if="component.quality_seal_confirmed_by_user" class="pc-muted">
                      · {{ component.quality_seal_confirmed_by_user.display_name }}
                    </span>
                  </dd>
                </template>
                <template v-if="component.quality_seal_expires_at">
                  <dt>{{ t("detail.qualitySealExpiresAt") }}</dt>
                  <dd>{{ formatDate(component.quality_seal_expires_at, locale) }}</dd>
                </template>
              </dl>
              <HButton
                v-if="authStore.canEdit"
                :label="t('detail.qualitySealConfirmAction')"
                :disabled="!canConfirmQualitySeal"
                @click="handleConfirmQualitySeal"
              />
              <p v-if="authStore.canEdit && !component.owner_user_id" class="pc-hint">{{ t("detail.qualitySealAssignOwnerHint") }}</p>
              <p v-else-if="authStore.canEdit && !canConfirmQualitySeal" class="pc-hint">{{ t("detail.qualitySealOwnerOnlyHint") }}</p>
            </section>

            <section class="pc-section pc-section--tinted">
              <h2 class="pc-section__title">{{ t("detail.metadata") }}</h2>
              <dl class="pc-kv">
                <dt>{{ t("detail.colVersion") }}</dt>
                <dd>v{{ component.version }}</dd>
                <dt>{{ t("detail.createdAt") }}</dt>
                <dd>{{ formatDate(component.created_at, locale) }}</dd>
                <dt>{{ t("detail.updatedAt") }}</dt>
                <dd>{{ formatDate(component.updated_at, locale) }}</dd>
                <dt>{{ t("detail.relationsCount") }}</dt>
                <dd>
                  <button type="button" class="detail__link-btn" @click="activeTab = 'relations'">{{ relations.length }}</button>
                </dd>
              </dl>
            </section>
          </aside>
        </div>
      </HTab>

      <HTab v-if="isTeam" value="members" :label="t('org.members')">
        <TeamMembersPanel :team-id="component.id" />
      </HTab>

      <HTab value="relations" :label="t('detail.tabRelations', { count: relations.length })">
        <EntityRelationsManager
          :component="component"
          :relations="relations"
          :meta-relation-types="metaRelationTypes"
          :element-types="elementTypes"
          @changed="reloadRelations"
        />
      </HTab>

      <HTab value="adrs" :label="t('nav.adrs')">
        <AssetAdrsPanel :component-id="component.id" :component-type="component.type" />
      </HTab>

      <HTab value="impact" :label="t('impact.tabTitle')">
        <div class="pc-page detail__impact">
          <div class="pc-toolbar">
            <span class="pc-toolbar__label">{{ t("impact.depthLabel") }}</span>
            <div class="pc-seg" role="group" :aria-label="t('impact.depthLabel')">
              <button
                v-for="d in [1, 2, 3, 4, 5]"
                :key="d"
                type="button"
                class="pc-seg__btn"
                :aria-pressed="impactDepth === d"
                @click="setImpactDepth(d)"
              >
                {{ d }}
              </button>
            </div>
          </div>

          <template v-if="impact">
            <section
              v-for="dir in (['upstream', 'downstream'] as const)"
              :key="dir"
              class="detail__impact-col"
            >
              <h3 class="pc-section__title">
                {{ dir === "upstream" ? t("impact.upstreamTitle", { count: impact.upstream.length }) : t("impact.downstreamTitle", { count: impact.downstream.length }) }}
              </h3>
              <HTable v-if="impact[dir].length > 0">
                <template #head>
                  <tr>
                    <th>{{ t("impact.colComponent") }}</th>
                    <th>{{ t("impact.colType") }}</th>
                    <th>{{ t("impact.colHop") }}</th>
                    <th>{{ t("impact.colRelation") }}</th>
                  </tr>
                </template>
                <tr v-for="item in impact[dir]" :key="`${dir}-${item.component_id}`">
                  <td><RouterLink :to="{ path: `/inventory/${item.component_id}`, query: { tab: 'impact' } }" class="pc-name-link">{{ item.name }}</RouterLink></td>
                  <td><HTag :label="item.type" color="neutral" /></td>
                  <td>{{ item.hop }}</td>
                  <td class="pc-muted">{{ getSmartRelationLabel(item.relation_type, "outgoing", locale) }}</td>
                </tr>
              </HTable>
              <p v-else class="pc-empty pc-empty__text">{{ t("impact.none") }}</p>
            </section>
          </template>
        </div>
      </HTab>

      <HTab value="subscriptions" :label="t('subscriptions.tabTitle', { count: subscriptions.length })">
        <div class="pc-page">
          <form v-if="authStore.canEdit" class="pc-toolbar" @submit.prevent="handleAddSubscription">
            <select v-model="newSubUserId" required :aria-label="t('subscriptions.userLabel')">
              <option value="" disabled>{{ t("subscriptions.userLabel") }}…</option>
              <option v-for="u in users" :key="u.id" :value="u.id">
                {{ u.display_name }} ({{ u.email }})
              </option>
            </select>
            <select v-model="newSubRole" required :aria-label="t('subscriptions.roleLabel')">
              <option v-for="role in SUBSCRIPTION_ROLES" :key="role" :value="role">{{ t(`roles.${role}`) }}</option>
            </select>
            <HButton :label="t('subscriptions.addAction')" type="submit" />
          </form>

          <HTable v-if="subscriptions.length > 0">
            <template #head>
              <tr>
                <th>{{ t("subscriptions.userLabel") }}</th>
                <th>{{ t("login.email") }}</th>
                <th>{{ t("subscriptions.roleLabel") }}</th>
                <th class="detail__th-actions"><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
              </tr>
            </template>
            <tr v-for="sub in subscriptions" :key="sub.id">
              <td><strong>{{ userLabel(sub.user_display_name || sub.user_email, sub.user_inactive) }}</strong></td>
              <td class="pc-muted">{{ sub.user_email }}</td>
              <td>
                <HTag
                  :label="t(`roles.${sub.role}`)"
                  :color="sub.role === 'Accountable' ? 'warning' : sub.role === 'Responsible' ? 'info' : 'neutral'"
                />
              </td>
              <td>
                <div class="pc-row-actions">
                  <HIconButton
                    v-if="authStore.canEdit"
                    :icon="iconTrash"
                    :label="t('admin.delete')"
                    tone="danger"
                    @click="handleDeleteSubscription(sub)"
                  />
                </div>
              </td>
            </tr>
          </HTable>
          <div v-else class="pc-empty">
            <p class="pc-empty__title">{{ t("subscriptions.emptyTitle") }}</p>
            <p class="pc-empty__text">{{ t("subscriptions.emptyText") }}</p>
          </div>
        </div>
      </HTab>

      <HTab
        v-if="['Application', 'SoftwareComponent', 'MicroComponent'].includes(component.type)"
        value="bom"
        :label="t('bom.tabTitle')"
      >
        <ComponentBomManager :component-id="component.id" />
      </HTab>

      <HTab value="versions" :label="t('detail.tabVersions', { count: versions.length })">
        <HTable>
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
            <td><span class="pc-badge">v{{ ver.version }}</span></td>
            <td>{{ ver.changed_by }}</td>
            <td>{{ ver.change_reason || "—" }}</td>
            <td class="pc-muted">{{ new Date(ver.changed_at).toLocaleString(locale) }}</td>
            <td>{{ ver.snapshot.name }} <span class="pc-muted">· {{ t(`lifecycle.${ver.snapshot.lifecycle_phase}`) }}</span></td>
          </tr>
        </HTable>
      </HTab>
    </HTabs>
  </div>

  <div v-else-if="errorMessage" class="pc-page">
    <p class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>
    <RouterLink to="/inventory">{{ t("detail.backToInventory") }}</RouterLink>
  </div>
</template>

<style scoped lang="scss">
.detail {
  &__overview {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 320px;
    gap: 1.25rem;
    align-items: start;
  }

  &__form {
    gap: 1rem;
  }

  &__fields {
    display: contents;
  }

  &__req {
    color: var(--neg-text);
  }

  &__aside {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    position: sticky;
    top: 1rem;
  }

  &__seal :deep(.h-btn) {
    width: 100%;
    max-width: none;
  }

  &__save-bar {
    display: flex;
    align-items: flex-end;
    gap: 0.75rem;
    position: sticky;
    bottom: 0;
    z-index: 10;
    margin: 0 -1.25rem -1rem;
    padding: 0.85rem 1.25rem;
    border-top: 1px solid var(--border);
    border-radius: 0 0 var(--pc-radius-lg) var(--pc-radius-lg);
    background: var(--surface);
  }

  &__dirty {
    line-height: var(--pc-control-h);
    white-space: nowrap;
    font-size: 0.8rem;
    font-weight: 500;
    color: var(--warn-text);
  }

  &__reason {
    flex: 1;
  }

  &__owner-chip {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--pc-control-h);
    padding: 0.2rem 0.3rem 0.2rem 0.35rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--pc-radius);
    background: var(--surface-2);
  }

  &__owner-name {
    flex: 1;
    min-width: 0;
    font-size: 0.875rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  &__avatar {
    width: 24px;
    height: 24px;
    flex-shrink: 0;
    border-radius: 999px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: var(--accent);
    color: var(--accent-fg);
    font-size: 0.6rem;
    font-weight: 700;
  }

  &__owner-search {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }

  &__owner-input {
    flex: none;
    max-width: none;
    min-width: 0;
  }

  &__owner-results {
    position: absolute;
    top: calc(var(--pc-control-h) + 4px);
    left: 0;
    right: 0;
    z-index: 20;
    margin: 0;
    padding: 0.3rem;
    list-style: none;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: var(--pop-shadow);
    max-height: 16rem;
    overflow-y: auto;
  }

  &__owner-option {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    padding: 0.4rem 0.5rem;
    border: none;
    border-radius: 7px;
    background: transparent;
    color: var(--foreground);
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:hover {
      background: var(--hover);
    }

    strong {
      display: block;
      font-size: 0.85rem;
      font-weight: 500;
    }

    small {
      display: block;
      font-size: 0.75rem;
      color: var(--muted);
    }
  }

  &__link-btn {
    border: none;
    background: none;
    padding: 0;
    color: var(--accent-text);
    font: inherit;
    font-weight: 500;
    cursor: pointer;
  }

  &__impact-col {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    min-width: 0;
  }

  &__th-actions {
    width: 3rem;
  }
}

@media (max-width: 640px) {
  .detail__save-bar {
    flex-wrap: wrap;
    justify-content: flex-end;
  }

  .detail__reason {
    flex-basis: 100%;
  }
}

@media (max-width: 1280px) {
  .detail__overview {
    grid-template-columns: 1fr;
  }

  .detail__aside {
    order: -1;
    position: static;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  }
}
</style>
