<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { iconArrowDown, iconArrowUp, iconEdit, iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HTable, HTag } from "@/components/ui";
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
import AdminOrganizationList from "@/components/AdminOrganizationList.vue";
import AdminTechnologySources from "@/components/AdminTechnologySources.vue";
import AdminEmails from "@/components/tasks/AdminEmails.vue";
import AdminUsersManager from "@/components/AdminUsersManager.vue";
import AdminQualitySealManager from "@/components/AdminQualitySealManager.vue";
import InventoryColumnsEditor from "@/components/InventoryColumnsEditor.vue";
import type { OrgListKind } from "@/api/organization";
import { useAuthStore } from "@/stores/auth";
import PageHeader from "@/components/PageHeader.vue";
import { confirmDelete } from "@/composables/confirmDelete";
import { vModalEscape } from "@/composables/vModalEscape";
import { centerInRow } from "@/utils/scroll";

const { t } = useI18n();
const authStore = useAuthStore();

const route = useRoute();
const router = useRouter();

type SectionKey =
  | "users"
  | "org-tags"
  | "org-locations"
  | "org-roles"
  | "levels"
  | "attributes"
  | "element-types"
  | "attribute-sets"
  | "kpis"
  | "adr-types"
  | "quality-seal"
  | "inventory-columns"
  | "tech-sources"
  | "emails"
  | "csv-import";

const ALL_GROUPS: { group: string; sections: { key: SectionKey; label: string }[] }[] = [
  {
    group: "tabUsers",
    sections: [{ key: "users", label: "tabUsers" }],
  },
  {
    group: "groupOrganization",
    sections: [
      { key: "org-tags", label: "tabOrgTags" },
      { key: "org-locations", label: "tabOrgLocations" },
      { key: "org-roles", label: "tabOrgRoles" },
    ],
  },
  {
    group: "groupMetamodel",
    sections: [
      { key: "levels", label: "tabLevels" },
      { key: "element-types", label: "tabElementTypes" },
      { key: "attributes", label: "tabAttributes" },
      { key: "attribute-sets", label: "tabAttributeSets" },
    ],
  },
  {
    group: "groupGovernance",
    sections: [
      { key: "kpis", label: "tabKpis" },
      { key: "adr-types", label: "tabAdrTypes" },
      { key: "quality-seal", label: "tabQualitySeal" },
    ],
  },
  {
    group: "groupData",
    sections: [
      { key: "inventory-columns", label: "tabInventoryColumns" },
      { key: "tech-sources", label: "tabTechSources" },
      { key: "emails", label: "tabEmails" },
      { key: "csv-import", label: "tabCsvImport" },
    ],
  },
];
function isAllowed(key: SectionKey): boolean {
  if (key === "users") return authStore.isAdmin && authStore.provider === "local";
  return authStore.isAdmin || (key === "kpis" && authStore.canManageKpis);
}
const groups = computed(() =>
  ALL_GROUPS.map((g) => ({ ...g, sections: g.sections.filter((sec) => isAllowed(sec.key)) })).filter(
    (g) => g.sections.length > 0,
  ),
);
const sections = computed(() => groups.value.flatMap((g) => g.sections));

function sectionFromRoute(): SectionKey {
  const q = String(route.query.section ?? "");
  return sections.value.find((sec) => sec.key === q)?.key ?? sections.value[0]?.key ?? "kpis";
}

const activeTab = ref<SectionKey>(sectionFromRoute());
const activeSection = computed(() => sections.value.find((sec) => sec.key === activeTab.value));

const kpis = useTemplateRef("kpis");
const adrTypes = useTemplateRef("adrTypes");
const orgList = useTemplateRef("orgList");
const ORG_LISTS: Partial<Record<SectionKey, OrgListKind>> = {
  "org-tags": "tags",
  "org-locations": "locations",
  "org-roles": "roles",
};
const orgListKind = computed(() => ORG_LISTS[activeTab.value]);
const groupNav = useTemplateRef("groupNav");
const sectionNav = useTemplateRef("sectionNav");
const activeGroup = computed(() => groups.value.find((g) => g.sections.some((sec) => sec.key === activeTab.value)));

/** On narrow screens both rows scroll sideways; keep the active entries in view. */
function revealActiveSection() {
  for (const nav of [groupNav.value, sectionNav.value]) {
    const item = nav?.querySelector<HTMLElement>("[aria-current]");
    if (nav && item) centerInRow(nav, item);
  }
}
watch(activeTab, revealActiveSection, { flush: "post" });
onMounted(revealActiveSection);

function selectGroup(group: (typeof groups.value)[number]) {
  if (group !== activeGroup.value) selectSection(group.sections[0].key);
}

function selectSection(key: SectionKey) {
  activeTab.value = key;
  formOpen.value = "";
  statusMessage.value = "";
  errorMessage.value = "";
  void router.replace({ query: { ...route.query, section: key } });
}

watch(
  [() => route.query.section, sections],
  () => {
    activeTab.value = sectionFromRoute();
  },
);

/** Which create/edit dialog is open (metamodel sections). */
const formOpen = ref<"" | "level" | "attribute" | "elementType" | "attributeSet">("");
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
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.load");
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
    formOpen.value = "";
    resetElementTypeForm();
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.save");
  }
}

async function handleDeleteElementType(id: string) {
  if (!authStore.accessToken) return;
  if (!(await confirmDelete(elementTypes.value.find((et) => et.id === id)?.label))) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteElementType(authStore.accessToken, id);
    statusMessage.value = t("admin.deleted");
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.delete");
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
    formOpen.value = "";
    resetSetForm();
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.save");
  }
}

async function handleDeleteAttributeSet(id: string) {
  if (!authStore.accessToken) return;
  if (!(await confirmDelete(attributeSets.value.find((set) => set.id === id)?.label))) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteAttributeSet(authStore.accessToken, id);
    statusMessage.value = t("admin.deleted");
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.delete");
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
    formOpen.value = "";
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.save");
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
    formOpen.value = "";
    editLevelName.value = "";
    editLevelDesc.value = "";
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.save");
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
  if (!(await confirmDelete(levels.value.find((lvl) => lvl.level_number === levelNumber)?.name))) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteCapabilityLevel(authStore.accessToken, levelNumber);
    statusMessage.value = t("admin.deleted");
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.delete");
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
    formOpen.value = "";
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.save");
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
    formOpen.value = "";
    resetAttributeForm();
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.save");
  }
}

async function handleDeleteAttribute(id: string) {
  if (!authStore.accessToken) return;
  if (!(await confirmDelete(attributes.value.find((def) => def.id === id)?.label))) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    await apiClient.deleteAttribute(authStore.accessToken, id);
    statusMessage.value = t("admin.deleted");
    await loadAll();
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("admin.errors.delete");
  }
}

function openNewLevel() {
  editLevelNum.value = Math.max(0, ...levels.value.map((l) => l.level_number)) + 1;
  editLevelName.value = "";
  editLevelDesc.value = "";
  editLevelColor.value = "info";
  formOpen.value = "level";
}

function openEditLevel(lvl: CapabilityLevelDTO) {
  selectLevelForEdit(lvl);
  formOpen.value = "level";
}

function openNewAttribute() {
  resetAttributeForm();
  formOpen.value = "attribute";
}

function openEditAttribute(def: AttributeDefinitionDTO) {
  selectAttributeForEdit(def);
  formOpen.value = "attribute";
}

function openNewElementType() {
  resetElementTypeForm();
  formOpen.value = "elementType";
}

function openEditElementType(et: ElementTypeDTO) {
  selectElementTypeForEdit(et);
  formOpen.value = "elementType";
}

function openNewAttributeSet() {
  resetSetForm();
  formOpen.value = "attributeSet";
}

function openEditAttributeSet(set: AttributeSetDTO) {
  selectSetForEdit(set);
  formOpen.value = "attributeSet";
}

function closeForm() {
  formOpen.value = "";
  errorMessage.value = "";
}

onMounted(loadAll);
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="t('admin.title')" />

    <nav v-if="groups.length > 1" ref="groupNav" class="admin__groups" :aria-label="t('admin.title')">
      <button
        v-for="grp in groups"
        :key="grp.group"
        type="button"
        class="admin__group"
        :aria-current="grp === activeGroup ? 'true' : undefined"
        @click="selectGroup(grp)"
      >
        {{ t(`admin.${grp.group}`) }}
      </button>
    </nav>

    <!-- The user list has its action in its own toolbar. -->
    <div v-if="activeSection && activeTab !== 'users'" class="admin__head">
      <nav
        v-if="activeGroup && activeGroup.sections.length > 1"
        ref="sectionNav"
        class="pc-seg admin__sections"
        :aria-label="t(`admin.${activeGroup.group}`)"
      >
        <button
          v-for="sec in activeGroup.sections"
          :key="sec.key"
          type="button"
          class="pc-seg__btn"
          :class="{ 'is-active': activeTab === sec.key }"
          :aria-current="activeTab === sec.key ? 'page' : undefined"
          @click="selectSection(sec.key)"
        >
          {{ t(`admin.${sec.label}`) }}
        </button>
      </nav>
      <h2 v-else class="admin__title">{{ t(`admin.${activeSection.label}`) }}</h2>

      <HButton v-if="activeTab === 'levels'" :label="t('admin.newLevel')" @click="openNewLevel" />
      <HButton v-else-if="activeTab === 'attributes'" :label="t('admin.newAttribute')" @click="openNewAttribute" />
      <HButton v-else-if="activeTab === 'element-types'" :label="t('admin.newElementType')" @click="openNewElementType" />
      <HButton v-else-if="activeTab === 'attribute-sets'" :label="t('admin.newAttributeSet')" @click="openNewAttributeSet" />
      <HButton v-else-if="activeTab === 'adr-types'" :label="t('adrTypeAdmin.new')" @click="adrTypes?.openCreate()" />
      <HButton v-else-if="orgListKind" :label="t(`org.newEntry.${orgListKind}`)" @click="orgList?.openCreate()" />
      <div v-else-if="activeTab === 'kpis'" class="admin__actions">
        <HButton :label="t('kpiAdmin.setTarget')" variant="secondary" @click="kpis?.openTargetDialog()" />
        <HButton :label="t('kpiAdmin.newKpi')" @click="kpis?.openKpiDialog()" />
      </div>
    </div>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok" role="status">{{ statusMessage }}</p>
    <p v-if="errorMessage && !formOpen" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

    <AdminUsersManager v-if="activeTab === 'users'" />
    <AdminOrganizationList v-else-if="orgListKind" ref="orgList" :kind="orgListKind" />

    <!-- Capability Levels -->
    <template v-else-if="activeTab === 'levels'">
      <HTable>
        <template #head>
          <tr>
            <th class="admin__col-num">#</th>
            <th>{{ t("admin.colName") }}</th>
            <th>{{ t("admin.colDescription") }}</th>
            <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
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
          <td><span class="admin__drag" aria-hidden="true">⋮⋮</span> <HTag :label="`L${lvl.level_number}`" color="info" /></td>
          <td class="admin__name">{{ lvl.name }}</td>
          <td class="pc-muted">{{ lvl.description }}</td>
          <td class="pc-row-actions">
            <HIconButton :icon="iconArrowUp" :label="t('admin.moveUp')" :disabled="idx === 0" @click="moveLevel(idx, -1)" />
            <HIconButton :icon="iconArrowDown" :label="t('admin.moveDown')" :disabled="idx === levels.length - 1" @click="moveLevel(idx, 1)" />
            <HIconButton :icon="iconEdit" :label="t('admin.edit')" @click="openEditLevel(lvl)" />
            <HIconButton :icon="iconTrash" :label="t('admin.delete')" tone="danger" @click="handleDeleteLevel(lvl.level_number)" />
          </td>
        </tr>
      </HTable>
      <p class="pc-hint">{{ t("admin.dragHint") }}</p>
    </template>

    <!-- Custom Attributes -->
    <HTable v-else-if="activeTab === 'attributes'">
      <template #head>
        <tr>
          <th>{{ t("admin.colName") }}</th>
          <th>{{ t("admin.attrKey") }}</th>
          <th>{{ t("admin.attrType") }}</th>
          <th>{{ t("admin.attrAssignments") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="def in attributes" :key="def.id">
        <td class="admin__name">{{ def.label }}</td>
        <td class="pc-mono">{{ def.key }}</td>
        <td><HTag :label="t(`fieldTypes.${def.field_type}`)" color="neutral" /></td>
        <td>
          <div class="admin__tags">
            <HTag
              v-for="a in def.assignments"
              :key="a.meta_type_key"
              :label="a.is_required ? `${a.meta_type_key} *` : a.meta_type_key"
              :color="a.is_required ? 'warning' : 'info'"
            />
          </div>
        </td>
        <td class="pc-row-actions">
          <HIconButton :icon="iconEdit" :label="t('admin.edit')" @click="openEditAttribute(def)" />
          <HIconButton :icon="iconTrash" :label="t('admin.delete')" tone="danger" @click="handleDeleteAttribute(def.id)" />
        </td>
      </tr>
    </HTable>

    <!-- Element Types -->
    <HTable v-else-if="activeTab === 'element-types'">
      <template #head>
        <tr>
          <th>{{ t("admin.colName") }}</th>
          <th>{{ t("inventory.colType") }}</th>
          <th>{{ t("admin.attrKey") }}</th>
          <th>{{ t("admin.colDescription") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="et in elementTypes" :key="et.id">
        <td class="admin__name">{{ et.label }}</td>
        <td>
          <div class="admin__tags">
            <HTag :label="et.meta_type_key" color="neutral" />
            <HTag v-if="et.capability_level_number" :label="`L${et.capability_level_number}`" color="info" />
          </div>
        </td>
        <td class="pc-mono">{{ et.key }}</td>
        <td class="pc-muted">{{ et.description }}</td>
        <td class="pc-row-actions">
          <HIconButton :icon="iconEdit" :label="t('admin.edit')" @click="openEditElementType(et)" />
          <HIconButton :icon="iconTrash" :label="t('admin.delete')" tone="danger" @click="handleDeleteElementType(et.id)" />
        </td>
      </tr>
    </HTable>

    <!-- Attribute Sets -->
    <HTable v-else-if="activeTab === 'attribute-sets'">
      <template #head>
        <tr>
          <th>{{ t("admin.colName") }}</th>
          <th>{{ t("admin.attrKey") }}</th>
          <th>{{ t("admin.tabAttributes") }}</th>
          <th>{{ t("admin.tabElementTypes") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="set in attributeSets" :key="set.id">
        <td class="admin__name">{{ set.label }}</td>
        <td class="pc-mono">{{ set.key }}</td>
        <td class="pc-mono">{{ set.items.length }}</td>
        <td>
          <div class="admin__tags">
            <HTag v-for="(b, idx) in set.bindings" :key="idx" :label="bindingLabel(b)" color="info" />
          </div>
        </td>
        <td class="pc-row-actions">
          <HIconButton :icon="iconEdit" :label="t('admin.edit')" @click="openEditAttributeSet(set)" />
          <HIconButton :icon="iconTrash" :label="t('admin.delete')" tone="danger" @click="handleDeleteAttributeSet(set.id)" />
        </td>
      </tr>
    </HTable>

    <AdminKpisManager ref="kpis" v-else-if="activeTab === 'kpis'" />
    <AdminAdrTypesManager ref="adrTypes" v-else-if="activeTab === 'adr-types'" />
    <AdminQualitySealManager v-else-if="activeTab === 'quality-seal'" />
    <AdminTechnologySources v-else-if="activeTab === 'tech-sources'" />
    <AdminEmails v-else-if="activeTab === 'emails'" />
    <InventoryColumnsEditor
      v-else-if="activeTab === 'inventory-columns'"
      mode="admin"
      :config="adminColumnConfig"
      :attribute-defs="attributes"
      @save="handleSaveAdminColumns"
    />
    <AdminCsvImportWizard
      v-else-if="activeTab === 'csv-import'"
      :meta-types="metaTypes"
      :levels="levels"
      :element-types="elementTypes"
      :attributes="attributes"
    />
  </div>

  <!-- Dialog: capability level -->
  <div v-if="formOpen === 'level'" class="pc-modal-backdrop" @click.self="closeForm">
    <form v-modal-escape="closeForm" class="pc-modal" role="dialog" aria-modal="true" @submit.prevent="handleSaveLevel">
      <div class="pc-modal__head">
        <h2 class="pc-modal__title">{{ t("admin.addOrEditLevel") }}</h2>
      </div>
      <div class="pc-field-row">
        <label class="pc-field admin__field-num">
          <span>{{ t("admin.levelNumber") }}</span>
          <input v-model.number="editLevelNum" type="number" min="1" required />
        </label>
        <label class="pc-field">
          <span>{{ t("admin.colName") }} *</span>
          <input v-model="editLevelName" type="text" required :placeholder="t('admin.levelNamePlaceholder')" />
        </label>
      </div>
      <label class="pc-field">
        <span>{{ t("admin.colDescription") }}</span>
        <textarea v-model="editLevelDesc" rows="2" />
      </label>
      <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="closeForm" />
        <HButton :label="t('admin.save')" type="submit" />
      </div>
    </form>
  </div>

  <!-- Dialog: custom attribute -->
  <div v-if="formOpen === 'attribute'" class="pc-modal-backdrop" @click.self="closeForm">
    <form v-modal-escape="closeForm" class="pc-modal pc-modal--wide" role="dialog" aria-modal="true" @submit.prevent="handleSaveAttribute">
      <div class="pc-modal__head">
        <h2 class="pc-modal__title">{{ editingAttrId ? t("admin.editAttribute") : t("admin.createAttribute") }}</h2>
      </div>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("admin.colName") }} *</span>
          <input v-model="attrLabel" type="text" required placeholder="Cost Center" />
        </label>
        <label class="pc-field">
          <span>{{ t("admin.attrKey") }} *</span>
          <input v-model="attrKey" type="text" required placeholder="cost_center" class="pc-mono" />
        </label>
        <label class="pc-field">
          <span>{{ t("admin.attrType") }}</span>
          <select v-model="attrType">
            <option v-for="ft in fieldTypes" :key="ft" :value="ft">{{ t(`fieldTypes.${ft}`) }}</option>
          </select>
        </label>
      </div>
      <label class="pc-field">
        <span>{{ t("admin.colDescription") }}</span>
        <input v-model="attrDesc" type="text" />
      </label>
      <label v-if="attrType === 'select' || attrType === 'multiselect' || attrType === 'radio'" class="pc-field">
        <span>{{ t("admin.attrOptionsHint") }}</span>
        <textarea v-model="attrOptionsText" rows="4" class="pc-mono" />
      </label>

      <fieldset class="admin__matrix">
        <legend>{{ t("admin.attrMatrixTitle") }}</legend>
        <div v-for="mt in metaTypes" :key="mt.key" class="admin__matrix-row">
          <label class="pc-check">
            <input v-model="assignmentMap[mt.key].enabled" type="checkbox" />
            <span>{{ mt.label }}</span>
          </label>
          <template v-if="assignmentMap[mt.key]?.enabled">
            <label class="pc-check">
              <input v-model="assignmentMap[mt.key].required" type="checkbox" />
              <span>{{ t("admin.requiredFlag") }}</span>
            </label>
            <input
              v-model="assignmentMap[mt.key].section"
              type="text"
              :placeholder="t('admin.sectionPlaceholder')"
              :aria-label="t('admin.sectionPlaceholder')"
              class="pc-input--sm"
            />
          </template>
        </div>
      </fieldset>

      <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="closeForm" />
        <HButton :label="t('admin.save')" type="submit" />
      </div>
    </form>
  </div>

  <!-- Dialog: element type -->
  <div v-if="formOpen === 'elementType'" class="pc-modal-backdrop" @click.self="closeForm">
    <form v-modal-escape="closeForm" class="pc-modal" role="dialog" aria-modal="true" @submit.prevent="handleSaveElementType">
      <div class="pc-modal__head">
        <h2 class="pc-modal__title">{{ editingEtId ? t("admin.editElementType") : t("admin.newElementType") }}</h2>
      </div>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("inventory.colType") }}</span>
          <select v-model="etMetaType">
            <option v-for="mt in metaTypes" :key="mt.key" :value="mt.key">{{ mt.label }}</option>
          </select>
        </label>
        <label v-if="etMetaType === 'Capability'" class="pc-field">
          <span>{{ t("admin.levelNumber") }}</span>
          <select v-model="etCapLevel">
            <option :value="null">{{ t("admin.allLevels") }}</option>
            <option v-for="lvl in levels" :key="lvl.level_number" :value="lvl.level_number">
              {{ lvl.name }} (L{{ lvl.level_number }})
            </option>
          </select>
        </label>
      </div>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("admin.colName") }} *</span>
          <input v-model="etLabel" type="text" required placeholder="Platform" />
        </label>
        <label class="pc-field">
          <span>{{ t("admin.attrKey") }} *</span>
          <input v-model="etKey" type="text" required placeholder="platform" class="pc-mono" />
        </label>
      </div>
      <label class="pc-field">
        <span>{{ t("admin.colDescription") }}</span>
        <textarea v-model="etDesc" rows="2" />
      </label>
      <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="closeForm" />
        <HButton :label="t('admin.save')" type="submit" />
      </div>
    </form>
  </div>

  <!-- Dialog: attribute set -->
  <div v-if="formOpen === 'attributeSet'" class="pc-modal-backdrop" @click.self="closeForm">
    <form v-modal-escape="closeForm" class="pc-modal pc-modal--wide" role="dialog" aria-modal="true" @submit.prevent="handleSaveAttributeSet">
      <div class="pc-modal__head">
        <h2 class="pc-modal__title">{{ editingSetId ? t("admin.editAttributeSet") : t("admin.newAttributeSet") }}</h2>
      </div>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("admin.colName") }} *</span>
          <input v-model="setLabel" type="text" required placeholder="Platform Governance" />
        </label>
        <label class="pc-field">
          <span>{{ t("admin.attrKey") }} *</span>
          <input v-model="setKey" type="text" required placeholder="platform_governance" class="pc-mono" />
        </label>
      </div>
      <label class="pc-field">
        <span>{{ t("admin.colDescription") }}</span>
        <input v-model="setDesc" type="text" />
      </label>

      <div class="pc-grid-2">
        <fieldset class="admin__matrix">
          <legend>{{ t("admin.tabAttributes") }}</legend>
          <div v-for="a in attributes" :key="a.id" class="admin__matrix-row">
            <label class="pc-check">
              <input v-model="setItemsMap[a.id].enabled" type="checkbox" />
              <span>{{ a.label }}</span>
            </label>
            <label v-if="setItemsMap[a.id]?.enabled" class="pc-check">
              <input v-model="setItemsMap[a.id].required" type="checkbox" />
              <span>{{ t("admin.requiredFlag") }}</span>
            </label>
          </div>
        </fieldset>
        <fieldset class="admin__matrix">
          <legend>{{ t("admin.tabElementTypes") }}</legend>
          <label v-for="et in elementTypes" :key="et.id" class="admin__matrix-row pc-check">
            <input v-model="setBoundElementTypes[et.id]" type="checkbox" />
            <span>{{ et.label }} <span class="pc-muted">· {{ et.meta_type_key }}</span></span>
          </label>
        </fieldset>
      </div>

      <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="closeForm" />
        <HButton :label="t('admin.save')" type="submit" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.admin__groups {
  display: flex;
  gap: 0.25rem;
  overflow: auto hidden;
  border-bottom: 1px solid var(--border);
}

.admin__group {
  padding: 0.6rem 0.85rem;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--muted);
  font: inherit;
  font-size: 0.875rem;
  font-weight: 500;
  line-height: 1.25rem;
  white-space: nowrap;
  cursor: pointer;

  &:hover {
    color: var(--foreground);
  }

  &[aria-current] {
    border-bottom-color: var(--accent-strong);
    color: var(--foreground);
  }

  &:focus-visible {
    outline: none;
    border-radius: 6px 6px 0 0;
    box-shadow: inset var(--focus-ring);
  }
}

.admin__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  min-height: var(--pc-control-h);

  :deep(.h-btn) {
    flex-shrink: 0;
  }
}

.admin__sections {
  min-width: 0;
  overflow: auto hidden;

  .pc-seg__btn {
    flex-shrink: 0;
    white-space: nowrap;
  }
}

.admin__actions {
  display: flex;
  gap: 0.6rem;
}

.admin__title {
  margin: 0;
  font-size: 1.05rem;
  font-weight: 600;
}

.admin__name {
  font-weight: 500;
  white-space: nowrap;
}

.admin__col-num {
  width: 5.5rem;
}

.admin__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem;
}

.admin__draggable-row {
  cursor: grab;
}

.admin__drag {
  color: var(--muted);
  letter-spacing: -0.15em;
  margin-right: 0.35rem;
}

.admin__field-num {
  max-width: 8rem;
}

.admin__matrix {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  margin: 0;
  padding: 0.75rem 0.9rem;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius);
  max-height: 18rem;
  overflow-y: auto;

  legend {
    padding: 0 0.3rem;
    font-size: 0.8rem;
    font-weight: 500;
    color: var(--muted);
  }
}

.admin__matrix-row {
  display: grid;
  grid-template-columns: minmax(10rem, 14rem) auto minmax(0, 13rem);
  align-items: center;
  column-gap: 1rem;
  min-height: 2rem;
}

@media (max-width: 640px) {
  .admin__matrix {
    max-height: none;
  }

  .admin__matrix-row:not(.pc-check) {
    grid-template-columns: minmax(0, 1fr) auto;
    row-gap: 0.35rem;

    > input {
      grid-column: 1 / -1;
      margin-bottom: 0.5rem;
    }
  }

  .admin__head {
    flex-wrap: wrap;
  }

  .admin__sections {
    max-width: 100%;
  }
}
</style>
