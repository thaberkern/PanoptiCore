<script setup lang="ts">
import { iconArrowSmallDown, iconArrowSmallUp, iconEdit, iconTrash } from "@sit-onyx/icons";
import {
  OnyxButton,
  OnyxCard,
  OnyxHeadline,
  OnyxIconButton,
  OnyxInput,
  OnyxPageLayout,
  OnyxTab,
  OnyxTable,
  OnyxTabs,
  OnyxTag,
} from "sit-onyx";
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  apiClient,
  type AttributeAssignmentDTO,
  type AttributeDefinitionDTO,
  type AttributeFieldType,
  type AttributeOptionDTO,
  type AttributeSetBindingDTO,
  type AttributeSetDTO,
  type AttributeSetItemDTO,
  type CapabilityLevelDTO,
  type ElementTypeDTO,
  type InventoryColumnConfigDTO,
  type MetaType,
} from "@/api/client";
import AdminCsvImportWizard from "@/components/AdminCsvImportWizard.vue";
import AdminAdrTypesManager from "@/components/AdminAdrTypesManager.vue";
import AdminKpisManager from "@/components/AdminKpisManager.vue";
import AdminQualitySealManager from "@/components/AdminQualitySealManager.vue";
import InventoryColumnsEditor from "@/components/InventoryColumnsEditor.vue";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const authStore = useAuthStore();

const activeTab = ref("levels");
const levels = ref<CapabilityLevelDTO[]>([]);
const elementTypes = ref<ElementTypeDTO[]>([]);
const attributes = ref<AttributeDefinitionDTO[]>([]);
const attributeSets = ref<AttributeSetDTO[]>([]);
const metaTypes = ref<MetaType[]>([]);
const adminColumnConfig = ref<InventoryColumnConfigDTO>({
  columns: [],
  default_sort_by: "updated_at",
  default_sort_dir: "desc",
  is_custom: false,
});
const statusMessage = ref("");
const errorMessage = ref("");

// Capability Level form
const editLevelNum = ref(4);
const editLevelName = ref("");
const editLevelDesc = ref("");
const editLevelColor = ref("info");

// Element Type form
const editingEtId = ref("");
const etMetaType = ref("Application");
const etCapLevel = ref<number | null>(null);
const etKey = ref("");
const etLabel = ref("");
const etDesc = ref("");
const etColor = ref("info");

// Attribute Set form
const editingSetId = ref("");
const setKey = ref("");
const setLabel = ref("");
const setDesc = ref("");
const setItemsMap = ref<Record<string, { enabled: boolean; required: boolean }>>({});
const setBoundMetaTypes = ref<Record<string, boolean>>({});
const setBoundElementTypes = ref<Record<string, boolean>>({});

// Custom Attribute form
const editingAttrId = ref("");
const attrKey = ref("");
const attrLabel = ref("");
const attrDesc = ref("");
const attrType = ref<AttributeFieldType>("select");
const attrOptionsText = ref("Cloud:Cloud:success\nOnPrem:OnPrem:danger");
const assignmentMap = ref<Record<string, { enabled: boolean; required: boolean; section: string }>>({});

const fieldTypes: AttributeFieldType[] = [
  "text",
  "textarea",
  "number",
  "checkbox",
  "select",
  "multiselect",
  "radio",
  "date",
  "url",
];

function initAssignmentMap(existing?: AttributeAssignmentDTO[]) {
  const next: Record<string, { enabled: boolean; required: boolean; section: string }> = {};
  for (const mt of metaTypes.value) {
    const found = existing?.find((a) => a.meta_type_key === mt.key);
    next[mt.key] = {
      enabled: Boolean(found),
      required: found?.is_required ?? false,
      section: found?.section ?? "General",
    };
  }
  assignmentMap.value = next;
}

function initSetMaps(existing?: AttributeSetDTO) {
  const items: Record<string, { enabled: boolean; required: boolean }> = {};
  for (const a of attributes.value) {
    const found = existing?.items.find((i) => i.attribute_id === a.id);
    items[a.id] = { enabled: Boolean(found), required: found?.is_required ?? false };
  }
  setItemsMap.value = items;

  const mts: Record<string, boolean> = {};
  for (const mt of metaTypes.value) {
    mts[mt.key] = Boolean(existing?.bindings.some((b) => b.meta_type_key === mt.key));
  }
  setBoundMetaTypes.value = mts;

  const ets: Record<string, boolean> = {};
  for (const et of elementTypes.value) {
    ets[et.id] = Boolean(existing?.bindings.some((b) => b.element_type_id === et.id));
  }
  setBoundElementTypes.value = ets;
}

async function loadAll() {
  if (!authStore.accessToken) return;
  errorMessage.value = "";
  try {
    const [mm, colCfg] = await Promise.all([
      apiClient.getMetaModel(authStore.accessToken),
      apiClient.getAdminInventoryColumns(authStore.accessToken),
    ]);
    metaTypes.value = mm.types;
    levels.value = mm.capability_levels;
    elementTypes.value = mm.element_types;
    attributes.value = mm.attributes;
    attributeSets.value = mm.attribute_sets;
    adminColumnConfig.value = colCfg;
    editLevelNum.value = (levels.value[levels.value.length - 1]?.level_number ?? 0) + 1;
    initAssignmentMap();
    initSetMaps();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to load admin configuration";
  }
}

function selectElementTypeForEdit(et: ElementTypeDTO) {
  editingEtId.value = et.id;
  etMetaType.value = et.meta_type_key;
  etCapLevel.value = et.capability_level_number ?? null;
  etKey.value = et.key;
  etLabel.value = et.label;
  etDesc.value = et.description;
  etColor.value = et.color_token;
}

function resetElementTypeForm() {
  editingEtId.value = "";
  etMetaType.value = "Application";
  etCapLevel.value = null;
  etKey.value = "";
  etLabel.value = "";
  etDesc.value = "";
  etColor.value = "info";
}

async function handleSaveElementType() {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  const payload = {
    meta_type_key: etMetaType.value,
    capability_level_number: etMetaType.value === "Capability" ? etCapLevel.value : null,
    key: etKey.value.trim(),
    label: etLabel.value.trim(),
    description: etDesc.value.trim(),
    color_token: etColor.value,
  };
  try {
    if (editingEtId.value) {
      await apiClient.updateElementType(authStore.accessToken, editingEtId.value, payload);
    } else {
      await apiClient.createElementType(authStore.accessToken, payload);
    }
    statusMessage.value = t("admin.saved");
    resetElementTypeForm();
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save element type";
  }
}

async function handleDeleteElementType(id: string) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteElementType(authStore.accessToken, id);
    statusMessage.value = t("admin.deleted");
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Cannot delete element type";
  }
}

function selectSetForEdit(set: AttributeSetDTO) {
  editingSetId.value = set.id;
  setKey.value = set.key;
  setLabel.value = set.label;
  setDesc.value = set.description;
  initSetMaps(set);
}

function resetSetForm() {
  editingSetId.value = "";
  setKey.value = "";
  setLabel.value = "";
  setDesc.value = "";
  initSetMaps();
}

async function handleSaveAttributeSet() {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";

  const items: AttributeSetItemDTO[] = Object.entries(setItemsMap.value)
    .filter(([, cfg]) => cfg.enabled)
    .map(([attrId, cfg], idx) => ({
      attribute_id: attrId,
      is_required: cfg.required,
      sort_order: (idx + 1) * 10,
    }));

  const bindings: AttributeSetBindingDTO[] = [];
  for (const [mtKey, enabled] of Object.entries(setBoundMetaTypes.value)) {
    if (enabled) bindings.push({ meta_type_key: mtKey, sort_order: 10 });
  }
  for (const [etId, enabled] of Object.entries(setBoundElementTypes.value)) {
    if (enabled) bindings.push({ element_type_id: etId, sort_order: 20 });
  }

  const payload = {
    key: setKey.value.trim(),
    label: setLabel.value.trim(),
    description: setDesc.value.trim(),
    items,
    bindings,
  };
  try {
    if (editingSetId.value) {
      await apiClient.updateAttributeSet(authStore.accessToken, editingSetId.value, payload);
    } else {
      await apiClient.createAttributeSet(authStore.accessToken, payload);
    }
    statusMessage.value = t("admin.saved");
    resetSetForm();
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save attribute set";
  }
}

async function handleDeleteAttributeSet(id: string) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteAttributeSet(authStore.accessToken, id);
    statusMessage.value = t("admin.deleted");
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to delete attribute set";
  }
}

function bindingLabel(b: AttributeSetBindingDTO): string {
  if (b.meta_type_key) return `All ${b.meta_type_key}`;
  if (b.element_type_id) {
    const found = elementTypes.value.find((e) => e.id === b.element_type_id);
    return found ? `${found.meta_type_key} → ${found.label}` : b.element_type_id;
  }
  return "—";
}

async function handleSaveAdminColumns(
  payload: Pick<InventoryColumnConfigDTO, "columns" | "default_sort_by" | "default_sort_dir">,
) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    adminColumnConfig.value = await apiClient.saveAdminInventoryColumns(authStore.accessToken, payload);
    statusMessage.value = t("admin.saved");
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save default columns";
  }
}

async function handleSaveLevel() {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.upsertCapabilityLevel(authStore.accessToken, editLevelNum.value, {
      name: editLevelName.value.trim() || `Level ${editLevelNum.value}`,
      description: editLevelDesc.value.trim(),
      color_token: editLevelColor.value,
    });
    statusMessage.value = t("admin.saved");
    editLevelName.value = "";
    editLevelDesc.value = "";
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save level";
  }
}

function selectLevelForEdit(lvl: CapabilityLevelDTO) {
  editLevelNum.value = lvl.level_number;
  editLevelName.value = lvl.name;
  editLevelDesc.value = lvl.description;
  editLevelColor.value = lvl.color_token;
}

async function handleDeleteLevel(levelNumber: number) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteCapabilityLevel(authStore.accessToken, levelNumber);
    statusMessage.value = t("admin.deleted");
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Cannot delete level";
  }
}

const draggedLevelIdx = ref<number | null>(null);

async function applyLevelOrder(nextOrder: number[]) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    const res = await apiClient.reorderCapabilityLevels(authStore.accessToken, nextOrder);
    levels.value = res.items;
    statusMessage.value = t("admin.saved");
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to reorder levels";
  }
}

async function moveLevel(idx: number, delta: number) {
  const target = idx + delta;
  if (target < 0 || target >= levels.value.length) return;
  const order = levels.value.map((l) => l.level_number);
  const [moved] = order.splice(idx, 1);
  order.splice(target, 0, moved);
  await applyLevelOrder(order);
}

async function onLevelDrop(targetIdx: number) {
  if (draggedLevelIdx.value === null || draggedLevelIdx.value === targetIdx) {
    draggedLevelIdx.value = null;
    return;
  }
  const order = levels.value.map((l) => l.level_number);
  const [moved] = order.splice(draggedLevelIdx.value, 1);
  order.splice(targetIdx, 0, moved);
  draggedLevelIdx.value = null;
  await applyLevelOrder(order);
}

function parseOptions(raw: string): AttributeOptionDTO[] {
  return raw
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const [val, lbl, col] = line.split(":").map((s) => s.trim());
      return { value: val, label: lbl || val, color: col || undefined };
    });
}

function selectAttributeForEdit(def: AttributeDefinitionDTO) {
  editingAttrId.value = def.id;
  attrKey.value = def.key;
  attrLabel.value = def.label;
  attrDesc.value = def.description;
  attrType.value = def.field_type;
  attrOptionsText.value = def.options
    .map((o) => [o.value, o.label, o.color].filter(Boolean).join(":"))
    .join("\n");
  initAssignmentMap(def.assignments);
}

function resetAttributeForm() {
  editingAttrId.value = "";
  attrKey.value = "";
  attrLabel.value = "";
  attrDesc.value = "";
  attrType.value = "select";
  attrOptionsText.value = "";
  initAssignmentMap();
}

async function handleSaveAttribute() {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";

  const assignments: AttributeAssignmentDTO[] = Object.entries(assignmentMap.value)
    .filter(([, cfg]) => cfg.enabled)
    .map(([metaKey, cfg], idx) => ({
      meta_type_key: metaKey,
      is_required: cfg.required,
      section: cfg.section || "General",
      sort_order: (idx + 1) * 10,
    }));

  const needsOptions =
    attrType.value === "select" || attrType.value === "multiselect" || attrType.value === "radio";

  const payload = {
    key: attrKey.value.trim(),
    label: attrLabel.value.trim(),
    description: attrDesc.value.trim(),
    field_type: attrType.value,
    options: needsOptions ? parseOptions(attrOptionsText.value) : [],
    assignments,
  };

  try {
    if (editingAttrId.value) {
      await apiClient.updateAttribute(authStore.accessToken, editingAttrId.value, payload);
    } else {
      await apiClient.createAttribute(authStore.accessToken, payload);
    }
    statusMessage.value = t("admin.saved");
    resetAttributeForm();
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save attribute";
  }
}

async function handleDeleteAttribute(id: string) {
  if (!authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteAttribute(authStore.accessToken, id);
    statusMessage.value = t("admin.deleted");
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to delete attribute";
  }
}

onMounted(loadAll);
</script>

<template>
  <OnyxPageLayout>
    <div class="admin">
      <OnyxHeadline is="h1">{{ t("admin.title") }}</OnyxHeadline>
      <p v-if="statusMessage" class="admin__status">{{ statusMessage }}</p>
      <p v-if="errorMessage" class="admin__error">{{ errorMessage }}</p>

      <OnyxTabs v-model="activeTab" :label="t('admin.title')">
        <!-- Tab 1: Capability Levels -->
        <OnyxTab value="levels" :label="t('admin.tabLevels')">
          <div class="admin__stack">
            <OnyxTable striped>
              <template #head>
                <tr>
                  <th>#</th>
                  <th>{{ t("admin.colName") }}</th>
                  <th>{{ t("admin.colDescription") }}</th>
                  <th>{{ t("admin.colActions") }}</th>
                </tr>
              </template>
              <tr
                v-for="(lvl, idx) in levels"
                :key="lvl.level_number"
                draggable="true"
                class="admin__draggable-row"
                @dragstart="draggedLevelIdx = idx"
                @dragover.prevent
                @drop.prevent="onLevelDrop(idx)"
                @dragend="draggedLevelIdx = null"
              >
                <td><OnyxTag :label="`L${lvl.level_number}`" color="info" /></td>
                <td><strong>{{ lvl.name }}</strong></td>
                <td>{{ lvl.description }}</td>
                <td class="admin__row-actions">
                  <OnyxIconButton
                    :icon="iconArrowSmallUp"
                    :label="t('admin.moveUp')"
                    color="neutral"
                    density="compact"
                    :disabled="idx === 0"
                    @click="moveLevel(idx, -1)"
                  />
                  <OnyxIconButton
                    :icon="iconArrowSmallDown"
                    :label="t('admin.moveDown')"
                    color="neutral"
                    density="compact"
                    :disabled="idx === levels.length - 1"
                    @click="moveLevel(idx, 1)"
                  />
                  <OnyxIconButton
                    :icon="iconEdit"
                    :label="t('admin.edit')"
                    color="neutral"
                    density="compact"
                    @click="selectLevelForEdit(lvl)"
                  />
                  <OnyxIconButton
                    :icon="iconTrash"
                    :label="t('admin.delete')"
                    color="danger"
                    density="compact"
                    @click="handleDeleteLevel(lvl.level_number)"
                  />
                </td>
              </tr>
            </OnyxTable>

            <OnyxCard>
              <OnyxHeadline is="h2">{{ t("admin.addOrEditLevel") }}</OnyxHeadline>
              <form class="admin__form-grid" @submit.prevent="handleSaveLevel">
                <label class="admin__field">
                  <span>{{ t("admin.levelNumber") }}</span>
                  <input v-model.number="editLevelNum" type="number" min="1" required class="admin__input" />
                </label>
                <OnyxInput v-model="editLevelName" :label="t('admin.colName')" placeholder="e.g. Value Stream" required />
                <OnyxInput v-model="editLevelDesc" :label="t('admin.colDescription')" />
                <OnyxButton :label="t('admin.save')" type="submit" />
              </form>
            </OnyxCard>
          </div>
        </OnyxTab>

        <!-- Tab 2: Custom Attributes -->
        <OnyxTab value="attributes" :label="t('admin.tabAttributes')">
          <div class="admin__stack">
            <OnyxTable striped>
              <template #head>
                <tr>
                  <th>{{ t("admin.attrKey") }}</th>
                  <th>{{ t("admin.colName") }}</th>
                  <th>{{ t("admin.attrType") }}</th>
                  <th>{{ t("admin.attrAssignments") }}</th>
                  <th>{{ t("admin.colActions") }}</th>
                </tr>
              </template>
              <tr v-for="def in attributes" :key="def.id">
                <td><code>{{ def.key }}</code></td>
                <td><strong>{{ def.label }}</strong></td>
                <td><OnyxTag :label="def.field_type" color="neutral" density="compact" /></td>
                <td>
                  <div class="admin__tags">
                    <OnyxTag
                      v-for="a in def.assignments"
                      :key="a.meta_type_key"
                      :label="a.is_required ? `${a.meta_type_key} *` : a.meta_type_key"
                      :color="a.is_required ? 'warning' : 'info'"
                      density="compact"
                    />
                  </div>
                </td>
                <td class="admin__row-actions">
                  <OnyxIconButton
                    :icon="iconEdit"
                    :label="t('admin.edit')"
                    color="neutral"
                    density="compact"
                    @click="selectAttributeForEdit(def)"
                  />
                  <OnyxIconButton
                    :icon="iconTrash"
                    :label="t('admin.delete')"
                    color="danger"
                    density="compact"
                    @click="handleDeleteAttribute(def.id)"
                  />
                </td>
              </tr>
            </OnyxTable>

            <OnyxCard>
              <OnyxHeadline is="h2">
                {{ editingAttrId ? t("admin.editAttribute") : t("admin.createAttribute") }}
              </OnyxHeadline>
              <form class="admin__stack" @submit.prevent="handleSaveAttribute">
                <div class="admin__form-grid">
                  <OnyxInput v-model="attrKey" :label="t('admin.attrKey')" placeholder="e.g. cost_center" required />
                  <OnyxInput v-model="attrLabel" :label="t('admin.colName')" placeholder="e.g. Cost Center" required />
                  <label class="admin__field">
                    <span>{{ t("admin.attrType") }}</span>
                    <select v-model="attrType" class="admin__input">
                      <option v-for="ft in fieldTypes" :key="ft" :value="ft">{{ ft }}</option>
                    </select>
                  </label>
                  <OnyxInput v-model="attrDesc" :label="t('admin.colDescription')" />
                </div>

                <label
                  v-if="attrType === 'select' || attrType === 'multiselect' || attrType === 'radio'"
                  class="admin__field"
                >
                  <span>{{ t("admin.attrOptionsHint") }}</span>
                  <textarea v-model="attrOptionsText" rows="4" class="admin__textarea" />
                </label>

                <div>
                  <h3>{{ t("admin.attrMatrixTitle") }}</h3>
                  <div class="admin__matrix">
                    <div v-for="mt in metaTypes" :key="mt.key" class="admin__matrix-row">
                      <label class="admin__check">
                        <input v-model="assignmentMap[mt.key].enabled" type="checkbox" />
                        <strong>{{ mt.label }}</strong> (<code>{{ mt.key }}</code>)
                      </label>
                      <label v-if="assignmentMap[mt.key]?.enabled" class="admin__check">
                        <input v-model="assignmentMap[mt.key].required" type="checkbox" />
                        <span>{{ t("admin.requiredFlag") }}</span>
                      </label>
                      <input
                        v-if="assignmentMap[mt.key]?.enabled"
                        v-model="assignmentMap[mt.key].section"
                        type="text"
                        placeholder="Section"
                        class="admin__input admin__input--sm"
                      />
                    </div>
                  </div>
                </div>

                <div class="admin__row-actions">
                  <OnyxButton :label="t('admin.save')" type="submit" />
                  <OnyxButton v-if="editingAttrId" :label="t('inventory.cancelAction')" mode="outline" @click="resetAttributeForm" />
                </div>
              </form>
            </OnyxCard>
          </div>
        </OnyxTab>

        <!-- Tab 3: Element Types (Subtypes) -->
        <OnyxTab value="element-types" :label="t('admin.tabElementTypes')">
          <div class="admin__stack">
            <OnyxTable striped>
              <template #head>
                <tr>
                  <th>{{ t("inventory.colType") }}</th>
                  <th>{{ t("admin.attrKey") }}</th>
                  <th>{{ t("admin.colName") }}</th>
                  <th>{{ t("admin.colDescription") }}</th>
                  <th>{{ t("admin.colActions") }}</th>
                </tr>
              </template>
              <tr v-for="et in elementTypes" :key="et.id">
                <td>
                  <OnyxTag :label="et.meta_type_key" color="neutral" density="compact" />
                  <OnyxTag
                    v-if="et.capability_level_number"
                    :label="`L${et.capability_level_number}`"
                    color="info"
                    density="compact"
                  />
                </td>
                <td><code>{{ et.key }}</code></td>
                <td><strong>{{ et.label }}</strong></td>
                <td>{{ et.description }}</td>
                <td class="admin__row-actions">
                  <OnyxIconButton
                    :icon="iconEdit"
                    :label="t('admin.edit')"
                    color="neutral"
                    density="compact"
                    @click="selectElementTypeForEdit(et)"
                  />
                  <OnyxIconButton
                    :icon="iconTrash"
                    :label="t('admin.delete')"
                    color="danger"
                    density="compact"
                    @click="handleDeleteElementType(et.id)"
                  />
                </td>
              </tr>
            </OnyxTable>

            <OnyxCard>
              <OnyxHeadline is="h2">{{ t("admin.tabElementTypes") }}</OnyxHeadline>
              <form class="admin__form-grid" @submit.prevent="handleSaveElementType">
                <label class="admin__field">
                  <span>{{ t("inventory.colType") }}</span>
                  <select v-model="etMetaType" class="admin__input">
                    <option v-for="mt in metaTypes" :key="mt.key" :value="mt.key">{{ mt.label }}</option>
                  </select>
                </label>
                <label v-if="etMetaType === 'Capability'" class="admin__field">
                  <span>{{ t("admin.levelNumber") }} (optional)</span>
                  <select v-model="etCapLevel" class="admin__input">
                    <option :value="null">All Levels</option>
                    <option v-for="lvl in levels" :key="lvl.level_number" :value="lvl.level_number">
                      {{ lvl.name }} (L{{ lvl.level_number }})
                    </option>
                  </select>
                </label>
                <OnyxInput v-model="etKey" :label="t('admin.attrKey')" placeholder="e.g. platform" required />
                <OnyxInput v-model="etLabel" :label="t('admin.colName')" placeholder="e.g. Platform" required />
                <OnyxInput v-model="etDesc" :label="t('admin.colDescription')" />
                <div class="admin__row-actions">
                  <OnyxButton :label="t('admin.save')" type="submit" />
                  <OnyxButton v-if="editingEtId" :label="t('inventory.cancelAction')" mode="outline" @click="resetElementTypeForm" />
                </div>
              </form>
            </OnyxCard>
          </div>
        </OnyxTab>

        <!-- Tab 4: Attribute Sets -->
        <OnyxTab value="attribute-sets" :label="t('admin.tabAttributeSets')">
          <div class="admin__stack">
            <OnyxTable striped>
              <template #head>
                <tr>
                  <th>{{ t("admin.attrKey") }}</th>
                  <th>{{ t("admin.colName") }}</th>
                  <th>{{ t("admin.tabAttributes") }}</th>
                  <th>{{ t("admin.tabElementTypes") }}</th>
                  <th>{{ t("admin.colActions") }}</th>
                </tr>
              </template>
              <tr v-for="set in attributeSets" :key="set.id">
                <td><code>{{ set.key }}</code></td>
                <td><strong>{{ set.label }}</strong></td>
                <td>{{ set.items.length }}</td>
                <td>
                  <div class="admin__tags">
                    <OnyxTag
                      v-for="(b, idx) in set.bindings"
                      :key="idx"
                      :label="bindingLabel(b)"
                      color="info"
                      density="compact"
                    />
                  </div>
                </td>
                <td class="admin__row-actions">
                  <OnyxIconButton
                    :icon="iconEdit"
                    :label="t('admin.edit')"
                    color="neutral"
                    density="compact"
                    @click="selectSetForEdit(set)"
                  />
                  <OnyxIconButton
                    :icon="iconTrash"
                    :label="t('admin.delete')"
                    color="danger"
                    density="compact"
                    @click="handleDeleteAttributeSet(set.id)"
                  />
                </td>
              </tr>
            </OnyxTable>

            <OnyxCard>
              <OnyxHeadline is="h2">{{ t("admin.tabAttributeSets") }}</OnyxHeadline>
              <form class="admin__stack" @submit.prevent="handleSaveAttributeSet">
                <div class="admin__form-grid">
                  <OnyxInput v-model="setKey" :label="t('admin.attrKey')" placeholder="e.g. platform_governance" required />
                  <OnyxInput v-model="setLabel" :label="t('admin.colName')" placeholder="e.g. Platform Governance" required />
                  <OnyxInput v-model="setDesc" :label="t('admin.colDescription')" />
                </div>

                <div>
                  <h3>{{ t("admin.tabAttributes") }}</h3>
                  <div class="admin__matrix">
                    <div v-for="a in attributes" :key="a.id" class="admin__matrix-row">
                      <label class="admin__check">
                        <input v-model="setItemsMap[a.id].enabled" type="checkbox" />
                        <strong>{{ a.label }}</strong> (<code>{{ a.key }}</code>)
                      </label>
                      <label v-if="setItemsMap[a.id]?.enabled" class="admin__check">
                        <input v-model="setItemsMap[a.id].required" type="checkbox" />
                        <span>{{ t("admin.requiredFlag") }}</span>
                      </label>
                    </div>
                  </div>
                </div>

                <div>
                  <h3>{{ t("admin.tabElementTypes") }}</h3>
                  <div class="admin__matrix">
                    <label v-for="et in elementTypes" :key="et.id" class="admin__matrix-row admin__check">
                      <input v-model="setBoundElementTypes[et.id]" type="checkbox" />
                      <span><strong>{{ et.meta_type_key }}</strong> → {{ et.label }}</span>
                    </label>
                  </div>
                </div>

                <div class="admin__row-actions">
                  <OnyxButton :label="t('admin.save')" type="submit" />
                  <OnyxButton v-if="editingSetId" :label="t('inventory.cancelAction')" mode="outline" @click="resetSetForm" />
                </div>
              </form>
            </OnyxCard>
          </div>
        </OnyxTab>

        <OnyxTab value="kpis" label="KPIs & Targets">
          <div class="admin__section">
            <AdminKpisManager />
          </div>
        </OnyxTab>

        <OnyxTab value="adr-types" label="ADR Types">
          <div class="admin__section">
            <AdminAdrTypesManager />
          </div>
        </OnyxTab>

        <OnyxTab value="quality-seal" :label="t('admin.tabQualitySeal')">
          <div class="admin__section">
            <AdminQualitySealManager />
          </div>
        </OnyxTab>

        <OnyxTab value="inventory-columns" :label="t('admin.tabInventoryColumns')">
          <InventoryColumnsEditor
            mode="admin"
            :config="adminColumnConfig"
            :attribute-defs="attributes"
            @save="handleSaveAdminColumns"
          />
        </OnyxTab>

        <OnyxTab value="csv-import" :label="t('admin.tabCsvImport')">
          <AdminCsvImportWizard
            :meta-types="metaTypes"
            :levels="levels"
            :element-types="elementTypes"
            :attributes="attributes"
          />
        </OnyxTab>
      </OnyxTabs>
    </div>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.admin {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-lg);

  &__stack {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-md);
  }

  &__form-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
    gap: var(--onyx-spacing-md);
    align-items: flex-end;
    margin-top: var(--onyx-spacing-sm);
  }

  &__field {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-3xs);
    font-size: 0.875rem;
  }

  &__input {
    height: 2.5rem;
    padding: 0 var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);

    &--sm {
      height: 2rem;
      max-width: 12rem;
    }
  }

  &__textarea {
    padding: var(--onyx-spacing-xs) var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);
    font-family: var(--onyx-font-family-mono), monospace;
  }

  &__matrix {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(22rem, 1fr));
    gap: var(--onyx-spacing-xs);
  }

  &__matrix-row {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-sm);
    padding: var(--onyx-spacing-xs) var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
  }

  &__check {
    display: inline-flex;
    align-items: center;
    gap: var(--onyx-spacing-2xs);
    font-size: 0.875rem;
    cursor: pointer;
  }

  &__tags {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-3xs);
  }

  &__row-actions {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-3xs);
  }

  &__draggable-row {
    cursor: grab;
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
