<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HInput, HTable, HTag } from "@/components/ui";
import {
  apiClient,
  type ComponentDTO,
  type ElementTypeDTO,
  type LifecyclePhase,
  type MetaRelationType,
  type RelationDTO,
} from "@/api/client";
import {
  buildSmartRelationOptions,
  getSmartRelationLabel,
  type SmartRelationOption,
} from "@/arm/relationLabels";
import { useAuthStore } from "@/stores/auth";
import { LIFECYCLE_PHASES } from "@/utils/lifecycle";
import { confirmDelete } from "@/composables/confirmDelete";
import { formatDate } from "@/utils/format";
import { today } from "@/utils/roadmap";

const props = defineProps<{
  component: ComponentDTO;
  relations: RelationDTO[];
  metaRelationTypes: MetaRelationType[];
  elementTypes: ElementTypeDTO[];
}>();

const emit = defineEmits<{
  changed: [];
}>();

const { t, locale } = useI18n();
const authStore = useAuthStore();

const allComponents = ref<ComponentDTO[]>([]);
const selectedOptionId = ref("");
const targetSearch = ref("");
const selectedTargetId = ref("");
const changeReason = ref("");

// Expandable advanced metadata
const showAdvanced = ref(false);
const showAddForm = ref(props.relations.length === 0);
const validFrom = ref("");
const validTo = ref("");
const protocolNote = ref("");

// Inline Quick-Create
const showQuickCreate = ref(false);
const qcType = ref("");
const qcElementTypeId = ref("");
const qcName = ref("");
const qcLifecycle = ref<LifecyclePhase>("Active");

const statusMessage = ref("");
const errorMessage = ref("");
const saving = ref(false);

const smartOptions = computed<SmartRelationOption[]>(() =>
  buildSmartRelationOptions(props.component.type, props.metaRelationTypes, locale.value),
);

const activeOption = computed<SmartRelationOption | undefined>(() =>
  smartOptions.value.find((o) => o.id === selectedOptionId.value),
);

watch(
  smartOptions,
  (opts) => {
    if (opts.length > 0 && !opts.some((o) => o.id === selectedOptionId.value)) {
      selectedOptionId.value = opts[0].id;
    }
  },
  { immediate: true },
);

const existingLinksSet = computed(() => {
  const set = new Set<string>();
  for (const r of props.relations) {
    set.add(`${r.source_id}|${r.target_id}|${r.relation_type}`);
  }
  return set;
});

const filteredTargets = computed(() => {
  const opt = activeOption.value;
  if (!opt) return [];
  const q = targetSearch.value.trim().toLowerCase();

  return allComponents.value.filter((c) => {
    if (c.id === props.component.id) return false;
    if (!opt.allowedOtherTypes.includes(c.type)) return false;

    const srcId = opt.direction === "outgoing" ? props.component.id : c.id;
    const tgtId = opt.direction === "outgoing" ? c.id : props.component.id;
    if (existingLinksSet.value.has(`${srcId}|${tgtId}|${opt.relationKey}`)) {
      return false;
    }

    if (q && !c.name.toLowerCase().includes(q) && !c.type.toLowerCase().includes(q)) {
      return false;
    }
    return true;
  });
});

watch(filteredTargets, (list) => {
  if (list.length > 0 && !list.some((c) => c.id === selectedTargetId.value)) {
    selectedTargetId.value = list[0].id;
  } else if (list.length === 0) {
    selectedTargetId.value = "";
  }
});

const qcElementTypes = computed(() =>
  props.elementTypes.filter((et) => et.meta_type_key === qcType.value),
);

watch(qcType, () => {
  const list = qcElementTypes.value;
  qcElementTypeId.value = list[0]?.id ?? "";
});

async function loadAllComponents() {
  if (!authStore.accessToken) return;
  try {
    const page = await apiClient.listComponents(authStore.accessToken, { limit: 200 });
    allComponents.value = page.items;
  } catch {
    // non-fatal
  }
}

function openQuickCreate() {
  const opt = activeOption.value;
  if (!opt) return;
  qcType.value = opt.allowedOtherTypes[0] ?? "Application";
  qcName.value = targetSearch.value.trim();
  qcLifecycle.value = "Active";
  qcElementTypeId.value = qcElementTypes.value[0]?.id ?? "";
  showQuickCreate.value = true;
}

async function createRelationForTarget(targetId: string) {
  const opt = activeOption.value;
  if (!authStore.accessToken || !opt || !targetId) return;

  const sourceId = opt.direction === "outgoing" ? props.component.id : targetId;
  const resolvedTargetId = opt.direction === "outgoing" ? targetId : props.component.id;

  const attributes: Record<string, unknown> = {};
  if (protocolNote.value.trim()) {
    attributes.notes = protocolNote.value.trim();
  }

  await apiClient.createRelation(authStore.accessToken, {
    source_id: sourceId,
    target_id: resolvedTargetId,
    relation_type: opt.relationKey,
    attributes: Object.keys(attributes).length > 0 ? attributes : undefined,
    valid_from: validFrom.value ? new Date(validFrom.value).toISOString() : undefined,
    valid_to: validTo.value ? new Date(validTo.value).toISOString() : undefined,
    change_reason: changeReason.value.trim() || "linked via UI",
  });

  changeReason.value = "";
  protocolNote.value = "";
  validFrom.value = "";
  validTo.value = "";
  targetSearch.value = "";
  statusMessage.value = t("relationsUi.addedSuccess");
  emit("changed");
}

async function handleAddRelation() {
  if (!selectedTargetId.value) return;
  saving.value = true;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await createRelationForTarget(selectedTargetId.value);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("relationsUi.addFailed");
  } finally {
    saving.value = false;
  }
}

async function handleQuickCreateAndLink() {
  if (!authStore.accessToken || !qcName.value.trim() || !qcType.value) return;
  saving.value = true;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    const created = await apiClient.createComponent(authStore.accessToken, {
      type: qcType.value,
      element_type_id: qcElementTypeId.value || undefined,
      name: qcName.value.trim(),
      description: "",
      lifecycle_phase: qcLifecycle.value,
      change_reason: "quick-created while linking relation",
    });
    await loadAllComponents();
    await createRelationForTarget(created.id);
    showQuickCreate.value = false;
    qcName.value = "";
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Quick create failed";
  } finally {
    saving.value = false;
  }
}

async function handleDeleteRelation(rel: RelationDTO) {
  if (!authStore.accessToken) return;
  if (!(await confirmDelete(`${getSmartRelationLabel(rel.relation_type, rowDirection(rel), locale.value)}: ${otherEntity(rel).name}`))) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteRelation(authStore.accessToken, rel.id);
    statusMessage.value = t("relationsUi.removedSuccess");
    emit("changed");
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("relationsUi.removeFailed");
  }
}

/** Relations outside their period are shown here only, maps and diagrams leave them out. */
function validity(rel: RelationDTO): { label: string; color: "info" | "neutral" } | null {
  const from = rel.valid_from?.slice(0, 10) ?? "";
  const to = rel.valid_to?.slice(0, 10) ?? "";
  if (to && to < today()) return { label: t("roadmap.relationExpired", { date: formatDate(to, locale.value) }), color: "neutral" };
  if (from > today()) return { label: t("roadmap.relationFuture", { date: formatDate(from, locale.value) }), color: "info" };
  return to ? { label: t("roadmap.relationUntil", { date: formatDate(to, locale.value) }), color: "neutral" } : null;
}

function rowDirection(rel: RelationDTO): "outgoing" | "incoming" {
  return rel.source_id === props.component.id ? "outgoing" : "incoming";
}

function otherEntity(rel: RelationDTO) {
  if (rel.source_id === props.component.id) {
    return {
      id: rel.target_id,
      name: rel.target_name || rel.target_id,
      type: rel.target_type || "",
    };
  }
  return {
    id: rel.source_id,
    name: rel.source_name || rel.source_id,
    type: rel.source_type || "",
  };
}

onMounted(loadAllComponents);
</script>

<template>
  <div class="pc-page rel-mgr">
    <div v-if="authStore.canEdit && smartOptions.length > 0" class="pc-toolbar">
      <span class="pc-hint">{{ t("relationsUi.hint") }}</span>
      <span class="pc-toolbar__spacer" />
      <HButton
        :label="showAddForm ? t('inventory.cancelAction') : t('relationsUi.addRelation')"
        :variant="showAddForm ? 'secondary' : 'primary'"
        @click="showAddForm = !showAddForm"
      />
    </div>

    <div v-if="authStore.canEdit && smartOptions.length > 0 && showAddForm" class="pc-section pc-section--tinted">
      <form class="rel-mgr__form" @submit.prevent="handleAddRelation">
        <div class="rel-mgr__row">
          <label class="pc-field">
            <span>{{ t("relationsUi.relationType") }}</span>
            <select v-model="selectedOptionId">
              <option v-for="opt in smartOptions" :key="opt.id" :value="opt.id">
                {{ opt.label }}
              </option>
            </select>
          </label>

          <HInput
            v-model="targetSearch"
            :label="t('relationsUi.searchTarget')"
            type="search"
            :placeholder="activeOption ? activeOption.allowedOtherTypes.join(', ') : ''"
          />

          <label class="pc-field">
            <span>{{ t("relationsUi.targetEntity") }} ({{ filteredTargets.length }})</span>
            <select v-model="selectedTargetId" :disabled="filteredTargets.length === 0">
              <option v-if="filteredTargets.length === 0" value="">{{ t("relationsUi.noMatchingTargets") }}</option>
              <option v-for="c in filteredTargets" :key="c.id" :value="c.id">
                {{ c.name }} ({{ c.type }})
              </option>
            </select>
          </label>

          <HButton
            :label="t('relationsUi.addAction')"
            type="submit"
            :disabled="!selectedTargetId"
            :loading="saving"
          />
        </div>

        <div class="rel-mgr__secondary">
          <HButton
            :label="showAdvanced ? t('relationsUi.hideAdvanced') : t('relationsUi.showAdvanced')"
            variant="ghost"
            size="sm"
            @click="showAdvanced = !showAdvanced"
          />
          <HButton
            v-if="activeOption"
            :label="
              targetSearch.trim()
                ? t('relationsUi.quickCreateNamed', { name: targetSearch.trim(), type: activeOption.allowedOtherTypes[0] })
                : t('relationsUi.quickCreateGeneric', { type: activeOption.allowedOtherTypes[0] })
            "
            variant="secondary"
            size="sm"
            @click="openQuickCreate"
          />
        </div>

        <!-- Expandable Advanced Metadata -->
        <div v-if="showAdvanced" class="rel-mgr__advanced">
          <HInput v-model="changeReason" :label="t('detail.changeReasonLabel')" />
          <HInput v-model="protocolNote" :label="t('relationsUi.metadataNotes')" placeholder="e.g. REST / SLA 99.9%" />
          <label class="pc-field">
            <span>{{ t("relationsUi.validFrom") }}</span>
            <input v-model="validFrom" type="date" />
          </label>
          <label class="pc-field">
            <span>{{ t("relationsUi.validTo") }}</span>
            <input v-model="validTo" type="date" />
          </label>
        </div>
      </form>

      <!-- Inline Quick-Create Panel -->
      <div v-if="showQuickCreate && activeOption" class="rel-mgr__quick-create">
        <h4>{{ t("relationsUi.quickCreateTitle") }}</h4>
        <form class="rel-mgr__row" @submit.prevent="handleQuickCreateAndLink">
          <label class="pc-field">
            <span>{{ t("inventory.typeLabel") }}</span>
            <select v-model="qcType">
              <option v-for="tp in activeOption.allowedOtherTypes" :key="tp" :value="tp">
                {{ tp }}
              </option>
            </select>
          </label>

          <label v-if="qcElementTypes.length > 0" class="pc-field">
            <span>{{ t("admin.tabElementTypes") }} *</span>
            <select v-model="qcElementTypeId" required>
              <option v-for="et in qcElementTypes" :key="et.id" :value="et.id">
                {{ et.label }}
              </option>
            </select>
          </label>

          <HInput v-model="qcName" :label="t('inventory.nameLabel')" required />

          <label class="pc-field">
            <span>{{ t("inventory.lifecycleLabel") }}</span>
            <select v-model="qcLifecycle">
              <option v-for="lc in LIFECYCLE_PHASES" :key="lc" :value="lc">{{ t(`lifecycle.${lc}`) }}</option>
            </select>
          </label>

          <div class="rel-mgr__qc-actions">
            <HButton :label="t('relationsUi.createAndLink')" type="submit" :loading="saving" />
            <HButton :label="t('inventory.cancelAction')" variant="secondary" @click="showQuickCreate = false" />
          </div>
        </form>
      </div>
    </div>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok" role="status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

    <HTable v-if="relations.length > 0">
      <template #head>
        <tr>
          <th>{{ t("relationsUi.relationType") }}</th>
          <th>{{ t("relationsUi.linkedEntity") }}</th>
          <th>{{ t("detail.colVersion") }}</th>
          <th v-if="authStore.canDelete" class="rel-mgr__th-actions"><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>

      <tr v-for="rel in relations" :key="rel.id">
        <td>
          <div class="rel-mgr__cell">
            <span
              class="rel-mgr__dir"
              :class="`rel-mgr__dir--${rowDirection(rel)}`"
              :title="rowDirection(rel) === 'outgoing' ? t('relationsUi.outgoing') : t('relationsUi.incoming')"
            >
              {{ rowDirection(rel) === "outgoing" ? "→" : "←" }}
            </span>
            <span>{{ getSmartRelationLabel(rel.relation_type, rowDirection(rel), locale) }}</span>
          </div>
        </td>
        <td>
          <div class="rel-mgr__cell">
            <RouterLink :to="{ path: `/inventory/${otherEntity(rel).id}`, query: { tab: 'relations' } }" class="pc-name-link">
              {{ otherEntity(rel).name }}
            </RouterLink>
            <HTag v-if="otherEntity(rel).type" :label="otherEntity(rel).type" color="neutral" />
            <HTag v-if="validity(rel)" :label="validity(rel)!.label" :color="validity(rel)!.color" />
          </div>
        </td>
        <td class="pc-muted">v{{ rel.version }}</td>
        <td v-if="authStore.canDelete">
          <div class="pc-row-actions">
            <HIconButton
              :icon="iconTrash"
              :label="t('admin.delete')"
              tone="danger"
              @click="handleDeleteRelation(rel)"
            />
          </div>
        </td>
      </tr>
    </HTable>
    <div v-else class="pc-empty">
      <p class="pc-empty__title">{{ t("relationsUi.emptyTitle") }}</p>
      <p class="pc-empty__text">{{ t("relationsUi.empty") }}</p>
    </div>
  </div>
</template>

<style scoped lang="scss">
.rel-mgr {
  gap: 1rem;

  &__form {
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
  }

  &__row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
    gap: 0.75rem 1rem;
    align-items: end;
  }

  &__secondary {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }

  &__advanced {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
    gap: 0.75rem 1rem;
    padding-top: 0.9rem;
    border-top: 1px solid var(--border);
  }

  &__quick-create {
    margin-top: 1rem;
    padding-top: 1rem;
    border-top: 1px dashed var(--border-strong);

    h4 {
      margin: 0 0 0.75rem;
      font-size: 0.9rem;
      font-weight: 600;
    }
  }

  &__qc-actions {
    display: flex;
    gap: 0.5rem;
  }

  &__cell {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    flex-wrap: wrap;
  }

  &__dir {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    border-radius: 6px;
    font-size: 0.8rem;
    background: var(--surface-2);
    color: var(--muted);
    border: 1px solid var(--border);

    &--outgoing {
      background: var(--accent-soft);
      color: var(--accent-text);
      border-color: transparent;
    }
  }

  &__th-actions {
    width: 3rem;
  }
}
</style>
