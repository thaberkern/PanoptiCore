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

const canWrite = computed(
  () =>
    authStore.hasRole("Contributor") ||
    authStore.hasRole("Architect") ||
    authStore.hasRole("Admin"),
);
const canDelete = computed(() => authStore.hasRole("Architect") || authStore.hasRole("Admin"));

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
    errorMessage.value = err instanceof Error ? err.message : "Failed to add relation";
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

async function handleDeleteRelation(relId: string) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteRelation(authStore.accessToken, relId);
    statusMessage.value = t("relationsUi.removedSuccess");
    emit("changed");
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to remove relation";
  }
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
  <div class="rel-mgr">
    <OnyxCard v-if="canWrite && smartOptions.length > 0">
      <form class="rel-mgr__form" @submit.prevent="handleAddRelation">
        <div class="rel-mgr__row">
          <label class="rel-mgr__field">
            <span>{{ t("relationsUi.relationType") }}</span>
            <select v-model="selectedOptionId" class="rel-mgr__select">
              <option v-for="opt in smartOptions" :key="opt.id" :value="opt.id">
                {{ opt.label }}
              </option>
            </select>
          </label>

          <OnyxInput
            v-model="targetSearch"
            :label="t('relationsUi.searchTarget')"
            type="search"
            :placeholder="activeOption ? activeOption.allowedOtherTypes.join(', ') : ''"
          />

          <label class="rel-mgr__field">
            <span>{{ t("relationsUi.targetEntity") }} ({{ filteredTargets.length }})</span>
            <select v-model="selectedTargetId" class="rel-mgr__select" :disabled="filteredTargets.length === 0">
              <option v-if="filteredTargets.length === 0" value="">{{ t("relationsUi.noMatchingTargets") }}</option>
              <option v-for="c in filteredTargets" :key="c.id" :value="c.id">
                {{ c.name }} ({{ c.type }})
              </option>
            </select>
          </label>

          <OnyxButton
            :label="t('relationsUi.addAction')"
            type="submit"
            :disabled="!selectedTargetId"
            :loading="saving"
          />
        </div>

        <div class="rel-mgr__secondary">
          <OnyxButton
            :label="showAdvanced ? t('relationsUi.hideAdvanced') : t('relationsUi.showAdvanced')"
            mode="plain"
            density="compact"
            @click="showAdvanced = !showAdvanced"
          />
          <OnyxButton
            v-if="activeOption"
            :label="
              targetSearch.trim()
                ? t('relationsUi.quickCreateNamed', { name: targetSearch.trim(), type: activeOption.allowedOtherTypes[0] })
                : t('relationsUi.quickCreateGeneric', { type: activeOption.allowedOtherTypes[0] })
            "
            mode="outline"
            density="compact"
            @click="openQuickCreate"
          />
        </div>

        <!-- Expandable Advanced Metadata -->
        <div v-if="showAdvanced" class="rel-mgr__advanced">
          <OnyxInput v-model="changeReason" :label="t('detail.changeReasonLabel')" />
          <OnyxInput v-model="protocolNote" :label="t('relationsUi.metadataNotes')" placeholder="e.g. REST / SLA 99.9%" />
          <label class="rel-mgr__field">
            <span>{{ t("relationsUi.validFrom") }}</span>
            <input v-model="validFrom" type="date" class="rel-mgr__select" />
          </label>
          <label class="rel-mgr__field">
            <span>{{ t("relationsUi.validTo") }}</span>
            <input v-model="validTo" type="date" class="rel-mgr__select" />
          </label>
        </div>
      </form>

      <!-- Inline Quick-Create Panel -->
      <div v-if="showQuickCreate && activeOption" class="rel-mgr__quick-create">
        <h4>{{ t("relationsUi.quickCreateTitle") }}</h4>
        <form class="rel-mgr__row" @submit.prevent="handleQuickCreateAndLink">
          <label class="rel-mgr__field">
            <span>{{ t("inventory.typeLabel") }}</span>
            <select v-model="qcType" class="rel-mgr__select">
              <option v-for="tp in activeOption.allowedOtherTypes" :key="tp" :value="tp">
                {{ tp }}
              </option>
            </select>
          </label>

          <label v-if="qcElementTypes.length > 0" class="rel-mgr__field">
            <span>{{ t("admin.tabElementTypes") }} *</span>
            <select v-model="qcElementTypeId" required class="rel-mgr__select">
              <option v-for="et in qcElementTypes" :key="et.id" :value="et.id">
                {{ et.label }}
              </option>
            </select>
          </label>

          <OnyxInput v-model="qcName" :label="t('inventory.nameLabel')" required />

          <label class="rel-mgr__field">
            <span>{{ t("inventory.lifecycleLabel") }}</span>
            <select v-model="qcLifecycle" class="rel-mgr__select">
              <option value="Plan">Plan</option>
              <option value="PhaseIn">PhaseIn</option>
              <option value="Active">Active</option>
              <option value="PhaseOut">PhaseOut</option>
              <option value="EndOfLife">EndOfLife</option>
            </select>
          </label>

          <div class="rel-mgr__qc-actions">
            <OnyxButton :label="t('relationsUi.createAndLink')" type="submit" :loading="saving" />
            <OnyxButton :label="t('inventory.cancelAction')" mode="outline" @click="showQuickCreate = false" />
          </div>
        </form>
      </div>
    </OnyxCard>

    <p v-if="statusMessage" class="rel-mgr__status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="rel-mgr__error">{{ errorMessage }}</p>

    <OnyxTable striped>
      <template #head>
        <tr>
          <th>{{ t("relationsUi.relationType") }}</th>
          <th>{{ t("relationsUi.linkedEntity") }}</th>
          <th>{{ t("detail.colVersion") }}</th>
          <th v-if="canDelete">{{ t("admin.colActions") }}</th>
        </tr>
      </template>

      <tr v-for="rel in relations" :key="rel.id">
        <td>
          <div class="rel-mgr__cell">
            <OnyxTag
              :label="rowDirection(rel) === 'outgoing' ? '→' : '←'"
              :color="rowDirection(rel) === 'outgoing' ? 'info' : 'neutral'"
              density="compact"
            />
            <strong>{{ getSmartRelationLabel(rel.relation_type, rowDirection(rel), locale) }}</strong>
          </div>
        </td>
        <td>
          <div class="rel-mgr__cell">
            <OnyxLink :href="`/inventory/${otherEntity(rel).id}`">
              {{ otherEntity(rel).name }}
            </OnyxLink>
            <OnyxTag
              v-if="otherEntity(rel).type"
              :label="otherEntity(rel).type"
              color="neutral"
              density="compact"
            />
          </div>
        </td>
        <td>v{{ rel.version }}</td>
        <td v-if="canDelete">
          <OnyxButton
            :label="t('admin.delete')"
            color="danger"
            mode="outline"
            density="compact"
            @click="handleDeleteRelation(rel.id)"
          />
        </td>
      </tr>

      <template #empty>
        <OnyxEmpty>{{ t("relationsUi.empty") }}</OnyxEmpty>
      </template>
    </OnyxTable>
  </div>
</template>

<style scoped lang="scss">
.rel-mgr {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-md);

  &__form {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-sm);
  }

  &__row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
    gap: var(--onyx-spacing-md);
    align-items: flex-end;
  }

  &__secondary {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--onyx-spacing-sm);
  }

  &__advanced {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
    gap: var(--onyx-spacing-md);
    padding-top: var(--onyx-spacing-sm);
    border-top: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
  }

  &__quick-create {
    margin-top: var(--onyx-spacing-md);
    padding-top: var(--onyx-spacing-md);
    border-top: 2px dashed var(--onyx-color-base-primary-500);

    h4 {
      margin: 0 0 var(--onyx-spacing-sm);
    }
  }

  &__qc-actions {
    display: flex;
    gap: var(--onyx-spacing-xs);
  }

  &__field {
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

  &__cell {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-2xs);
    flex-wrap: wrap;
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
