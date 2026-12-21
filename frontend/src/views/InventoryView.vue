<script setup lang="ts">
import {
  OnyxButton,
  OnyxCard,
  OnyxEmpty,
  OnyxHeadline,
  OnyxInput,
  OnyxPageLayout,
  OnyxTable,
  OnyxTag,
} from "sit-onyx";
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import {
  apiClient,
  type AdvancedFilterDTO,
  type AttributeDefinitionDTO,
  type AttributeSetDTO,
  type ComponentDTO,
  type ComponentTreeNodeDTO,
  type ElementTypeDTO,
  type InventoryColumnConfigDTO,
  type LifecyclePhase,
  type MetaType,
} from "@/api/client";
import AdvancedFilterBar from "@/components/AdvancedFilterBar.vue";
import DynamicAttributesForm from "@/components/DynamicAttributesForm.vue";
import InventoryColumnsEditor from "@/components/InventoryColumnsEditor.vue";
import { useAuthStore } from "@/stores/auth";

const { t, locale } = useI18n();
const authStore = useAuthStore();
const route = useRoute();
const router = useRouter();

// View mode & cursor-based Infinite Scroll (SPEC-0013)
const viewMode = ref<"list" | "tree">(route.query.view === "tree" ? "tree" : "list");
const pageSize = ref(50);
const totalItems = ref(0);
const nextCursor = ref("");
const hasMore = ref(false);
const scrollSentinel = ref<HTMLElement | null>(null);
let observer: IntersectionObserver | null = null;
let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null;

// Sorting
const sortBy = ref("updated_at");
const sortDir = ref<"asc" | "desc">("desc");

// Data & meta-model
const items = ref<ComponentDTO[]>([]);
const metaTypes = ref<MetaType[]>([]);
const elementTypes = ref<ElementTypeDTO[]>([]);
const attributeDefs = ref<AttributeDefinitionDTO[]>([]);
const attributeSets = ref<AttributeSetDTO[]>([]);

// Tree state (lazy-loaded per parent)
const treeRoots = ref<ComponentTreeNodeDTO[]>([]);
const expandedIds = ref<Set<string>>(new Set());
const childrenByParent = ref<Record<string, { items: ComponentTreeNodeDTO[]; total: number; loading: boolean }>>({});

// Column configuration
const columnConfig = ref<InventoryColumnConfigDTO>({
  columns: [
    { key: "name", visible: true },
    { key: "type", visible: true },
    { key: "element_type", visible: true },
    { key: "lifecycle_phase", visible: true },
    { key: "version", visible: true },
    { key: "attr:hosting_model", visible: true },
    { key: "description", visible: true },
  ],
  default_sort_by: "updated_at",
  default_sort_dir: "desc",
  is_custom: false,
});
const showColumnEditor = ref(false);

// Search & filters
const searchQuery = ref(typeof route.query.q === "string" ? route.query.q : "");

watch(
  () => route.query.q,
  (nextQ) => {
    const val = typeof nextQ === "string" ? nextQ : "";
    if (val !== searchQuery.value) {
      searchQuery.value = val;
    }
  },
);
const selectedType = ref("");
const advancedFilter = ref<AdvancedFilterDTO>({ combinator: "AND", rules: [] });
const loading = ref(false);
const errorMessage = ref("");

// Create Fact Sheet form
const showCreate = ref(false);
const newType = ref("Application");
const newElementTypeId = ref("");
const newName = ref("");
const newDescription = ref("");
const newLifecycle = ref<LifecyclePhase>("Active");
const newAttributes = ref<Record<string, unknown>>({});

const availableElementTypes = computed(() =>
  elementTypes.value.filter((et) => et.meta_type_key === newType.value),
);

const elementTypeLabelById = computed(() => {
  const m = new Map<string, string>();
  for (const et of elementTypes.value) m.set(et.id, et.label);
  return m;
});

const attrLabelByKey = computed(() => {
  const m = new Map<string, string>();
  for (const a of attributeDefs.value) m.set(a.key, a.label);
  return m;
});

const visibleColumns = computed(() => columnConfig.value.columns.filter((c) => c.visible));

const loadedCount = computed(() =>
  viewMode.value === "tree" ? treeRoots.value.length : items.value.length,
);

const pageRangeText = computed(() => {
  if (totalItems.value === 0) return "0 / 0";
  return `${loadedCount.value.toLocaleString(locale.value)} / ${totalItems.value.toLocaleString(locale.value)}`;
});

watch(
  [newType, elementTypes],
  () => {
    const list = availableElementTypes.value;
    if (list.length > 0 && !list.some((et) => et.id === newElementTypeId.value)) {
      newElementTypeId.value = list[0].id;
    } else if (list.length === 0) {
      newElementTypeId.value = "";
    }
  },
  { immediate: true },
);

function buildEffectiveFilter(): AdvancedFilterDTO {
  const rules = [...advancedFilter.value.rules];
  if (selectedType.value) {
    rules.push({ field: "type", operator: "eq", value: selectedType.value });
  }
  return { combinator: advancedFilter.value.combinator, rules };
}

async function initMetaAndColumns() {
  if (!authStore.accessToken) return;
  const [mm, colCfg] = await Promise.all([
    apiClient.getMetaModel(authStore.accessToken),
    apiClient.getInventoryColumns(authStore.accessToken),
  ]);
  metaTypes.value = mm.types;
  elementTypes.value = mm.element_types;
  attributeDefs.value = mm.attributes;
  attributeSets.value = mm.attribute_sets;
  columnConfig.value = colCfg;
  sortBy.value = colCfg.default_sort_by || "updated_at";
  sortDir.value = colCfg.default_sort_dir === "asc" ? "asc" : "desc";
}

async function loadData(reset = false) {
  if (!authStore.accessToken || loading.value) return;
  if (reset) {
    nextCursor.value = "";
    hasMore.value = false;
  }
  loading.value = true;
  errorMessage.value = "";

  const filter = buildEffectiveFilter();

  try {
    if (viewMode.value === "tree") {
      if (reset) {
        expandedIds.value = new Set();
        childrenByParent.value = {};
      }
      const page = await apiClient.queryComponentTree(authStore.accessToken, {
        query: searchQuery.value || undefined,
        filter,
        sort_by: sortBy.value,
        sort_dir: sortDir.value,
        cursor: reset ? undefined : nextCursor.value || undefined,
        limit: pageSize.value,
      });
      treeRoots.value = reset ? page.items : [...treeRoots.value, ...page.items];
      totalItems.value = page.total;
      nextCursor.value = page.next_cursor ?? "";
      hasMore.value = Boolean(page.has_more);
    } else {
      const page = await apiClient.queryComponents(authStore.accessToken, {
        query: searchQuery.value || undefined,
        filter,
        sort_by: sortBy.value,
        sort_dir: sortDir.value,
        cursor: reset ? undefined : nextCursor.value || undefined,
        limit: pageSize.value,
      });
      items.value = reset ? page.items : [...items.value, ...page.items];
      totalItems.value = page.total;
      nextCursor.value = page.next_cursor ?? "";
      hasMore.value = Boolean(page.has_more);
    }
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to load inventory";
  } finally {
    loading.value = false;
  }
}

function setViewMode(mode: "list" | "tree") {
  if (viewMode.value === mode) return;
  viewMode.value = mode;
  void router.replace({ query: { ...route.query, view: mode } });
  void loadData(true);
}

function toggleSort(colKey: string) {
  if (sortBy.value === colKey) {
    sortDir.value = sortDir.value === "asc" ? "desc" : "asc";
  } else {
    sortBy.value = colKey;
    sortDir.value = "asc";
  }
  void loadData(true);
}

function onSearchInput() {
  if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
  searchDebounceTimer = setTimeout(() => {
    void loadData(true);
  }, 300);
}

async function toggleExpand(node: ComponentTreeNodeDTO) {
  const id = node.component.id;
  if (expandedIds.value.has(id)) {
    const next = new Set(expandedIds.value);
    next.delete(id);
    expandedIds.value = next;
    return;
  }
  const next = new Set(expandedIds.value);
  next.add(id);
  expandedIds.value = next;

  if (!childrenByParent.value[id]) {
    await fetchTreeChildren(id, 0);
  }
}

async function fetchTreeChildren(parentId: string, offset: number) {
  if (!authStore.accessToken) return;
  const existing = childrenByParent.value[parentId]?.items ?? [];
  childrenByParent.value = {
    ...childrenByParent.value,
    [parentId]: { items: existing, total: childrenByParent.value[parentId]?.total ?? 0, loading: true },
  };
  try {
    const page = await apiClient.queryComponentTree(authStore.accessToken, {
      parent_id: parentId,
      query: searchQuery.value || undefined,
      filter: buildEffectiveFilter(),
      sort_by: sortBy.value,
      sort_dir: sortDir.value,
      limit: pageSize.value,
      offset,
    });
    childrenByParent.value = {
      ...childrenByParent.value,
      [parentId]: {
        items: offset === 0 ? page.items : [...existing, ...page.items],
        total: page.total,
        loading: false,
      },
    };
  } catch {
    childrenByParent.value = {
      ...childrenByParent.value,
      [parentId]: { items: existing, total: existing.length, loading: false },
    };
  }
}

interface FlattenedTreeRow {
  kind: "node" | "load-more";
  key: string;
  depth: number;
  node?: ComponentTreeNodeDTO;
  parentId?: string;
  loadedCount?: number;
  totalCount?: number;
}

const flattenedTreeRows = computed<FlattenedTreeRow[]>(() => {
  const out: FlattenedTreeRow[] = [];
  function walk(list: ComponentTreeNodeDTO[], depth: number, visited: Set<string>) {
    for (const node of list) {
      const id = node.component.id;
      out.push({ kind: "node", key: `${depth}-${id}`, depth, node });
      if (expandedIds.value.has(id) && !visited.has(id)) {
        const branch = childrenByParent.value[id];
        if (branch && branch.items.length > 0) {
          const nextVisited = new Set(visited);
          nextVisited.add(id);
          walk(branch.items, depth + 1, nextVisited);
          if (branch.items.length < branch.total) {
            out.push({
              kind: "load-more",
              key: `more-${id}`,
              depth: depth + 1,
              parentId: id,
              loadedCount: branch.items.length,
              totalCount: branch.total,
            });
          }
        }
      }
    }
  }
  walk(treeRoots.value, 0, new Set());
  return out;
});

function columnLabel(key: string): string {
  if (key.startsWith("attr:")) {
    const k = key.slice(5);
    return attrLabelByKey.value.get(k) || k;
  }
  switch (key) {
    case "name":
      return t("inventory.colName");
    case "type":
      return t("inventory.colType");
    case "element_type":
      return t("admin.tabElementTypes");
    case "lifecycle_phase":
      return t("inventory.colLifecycle");
    case "owner":
      return t("inventory.colOwner");
    case "quality_seal":
      return t("inventory.colQualitySeal");
    case "version":
      return t("inventory.colVersion");
    case "description":
      return t("inventory.colDescription");
    case "tags":
      return "Tags";
    case "updated_at":
      return t("inventory.colUpdatedAt");
    case "created_at":
      return t("inventory.colCreatedAt");
    default:
      return key;
  }
}

function cellValue(c: ComponentDTO, colKey: string): string {
  if (colKey.startsWith("attr:")) {
    const val = c.attributes?.[colKey.slice(5)];
    if (val === undefined || val === null || val === "") return "—";
    if (typeof val === "boolean") return val ? "✓" : "—";
    if (Array.isArray(val)) return val.join(", ");
    return String(val);
  }
  switch (colKey) {
    case "element_type":
      return (c.element_type_id && elementTypeLabelById.value.get(c.element_type_id)) || "—";
    case "owner":
      return c.owner_user?.display_name || c.owner_user?.email || "—";
    case "quality_seal":
      return qualitySealLabel(c);
    case "version":
      return `v${c.version}`;
    case "tags":
      return c.tags?.length ? c.tags.join(", ") : "—";
    case "updated_at":
      return new Date(c.updated_at).toLocaleDateString(locale.value);
    case "created_at":
      return new Date(c.created_at).toLocaleDateString(locale.value);
    case "description":
      return c.description || "—";
    case "type":
      return c.type;
    default:
      return "";
  }
}

async function handleSaveUserColumns(
  payload: Pick<InventoryColumnConfigDTO, "columns" | "default_sort_by" | "default_sort_dir">,
) {
  if (!authStore.accessToken) return;
  try {
    const saved = await apiClient.saveUserInventoryColumns(authStore.accessToken, payload);
    columnConfig.value = saved;
    sortBy.value = saved.default_sort_by;
    sortDir.value = saved.default_sort_dir;
    showColumnEditor.value = false;
    await loadData(true);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to save columns";
  }
}

async function handleResetUserColumns() {
  if (!authStore.accessToken) return;
  try {
    const reset = await apiClient.resetUserInventoryColumns(authStore.accessToken);
    columnConfig.value = reset;
    sortBy.value = reset.default_sort_by;
    sortDir.value = reset.default_sort_dir;
    showColumnEditor.value = false;
    await loadData(true);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to reset columns";
  }
}

async function handleCreate() {
  if (!authStore.accessToken || !newName.value.trim()) return;
  try {
    const created = await apiClient.createComponent(authStore.accessToken, {
      type: newType.value,
      element_type_id: newElementTypeId.value || undefined,
      name: newName.value.trim(),
      description: newDescription.value.trim(),
      lifecycle_phase: newLifecycle.value,
      attributes: newAttributes.value,
      change_reason: "created via UI",
    });
    newName.value = "";
    newDescription.value = "";
    newAttributes.value = {};
    showCreate.value = false;
    await router.push(`/inventory/${created.id}`);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to create Fact Sheet";
  }
}

function lifecycleColor(phase: LifecyclePhase) {
  if (phase === "Active") return "success";
  if (phase === "Plan" || phase === "PhaseIn") return "info";
  if (phase === "PhaseOut") return "warning";
  return "danger";
}

function qualitySealLabel(c: ComponentDTO): string {
  if (!c.quality_seal_status) return "—";
  if (c.quality_seal_expiring_soon) return t("detail.qualitySealExpiringSoon");
  switch (c.quality_seal_status) {
    case "valid":
      return t("detail.qualitySealValid");
    case "broken":
      return t("detail.qualitySealBroken");
    case "unverified":
      return t("detail.qualitySealUnverified");
    default:
      return "—";
  }
}

function qualitySealColor(c: ComponentDTO): "success" | "warning" | "danger" | "neutral" {
  if (!c.quality_seal_status) return "neutral";
  if (c.quality_seal_expiring_soon) return "warning";
  switch (c.quality_seal_status) {
    case "valid":
      return "success";
    case "broken":
      return "danger";
    default:
      return "neutral";
  }
}

onMounted(async () => {
  try {
    await initMetaAndColumns();
    await loadData(true);
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : "Failed to initialize inventory";
  }

  if (typeof IntersectionObserver !== "undefined") {
    observer = new IntersectionObserver((entries) => {
      if (entries[0]?.isIntersecting && hasMore.value && !loading.value) {
        void loadData(false);
      }
    });
    if (scrollSentinel.value) {
      observer.observe(scrollSentinel.value);
    }
  }
});

onBeforeUnmount(() => {
  observer?.disconnect();
  if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
});
</script>

<template>
  <OnyxPageLayout>
    <div class="inventory">
      <div class="inventory__toolbar">
        <OnyxInput
          v-model="searchQuery"
          :label="t('inventory.searchLabel')"
          type="search"
          :placeholder="t('inventory.searchPlaceholder')"
          @update:model-value="onSearchInput"
          @keyup.enter="loadData(true)"
        />

        <label class="inventory__select-wrap">
          <span>{{ t("inventory.typeLabel") }}</span>
          <select v-model="selectedType" class="inventory__select" @change="loadData(true)">
            <option value="">{{ t("inventory.allTypes") }}</option>
            <option v-for="mt in metaTypes" :key="mt.key" :value="mt.key">
              {{ mt.label }}
            </option>
          </select>
        </label>

        <OnyxButton :label="t('inventory.searchAction')" mode="outline" @click="loadData(true)" />
        <OnyxButton
          :label="showCreate ? t('inventory.cancelAction') : t('inventory.newAction')"
          @click="showCreate = !showCreate"
        />
      </div>

      <AdvancedFilterBar
        v-model="advancedFilter"
        scope="inventory"
        :meta-types="metaTypes"
        :element-types="elementTypes"
        :attribute-defs="attributeDefs"
        @apply="loadData(true)"
      />

      <InventoryColumnsEditor
        v-if="showColumnEditor"
        mode="user"
        :config="columnConfig"
        :attribute-defs="attributeDefs"
        @save="handleSaveUserColumns"
        @reset="handleResetUserColumns"
        @close="showColumnEditor = false"
      />

      <OnyxCard v-if="showCreate" class="inventory__create">
        <OnyxHeadline is="h2">{{ t("inventory.createTitle") }}</OnyxHeadline>
        <form class="inventory__create-form" @submit.prevent="handleCreate">
          <label class="inventory__select-wrap">
            <span>{{ t("inventory.typeLabel") }}</span>
            <select v-model="newType" class="inventory__select">
              <option v-for="mt in metaTypes" :key="mt.key" :value="mt.key">
                {{ mt.label }}
              </option>
            </select>
          </label>
          <label v-if="availableElementTypes.length > 0" class="inventory__select-wrap">
            <span>{{ t("admin.tabElementTypes") }} *</span>
            <select v-model="newElementTypeId" required class="inventory__select">
              <option v-for="et in availableElementTypes" :key="et.id" :value="et.id">
                {{ et.label }}
              </option>
            </select>
          </label>
          <OnyxInput v-model="newName" :label="t('inventory.nameLabel')" required />
          <OnyxInput v-model="newDescription" :label="t('inventory.descriptionLabel')" />
          <label class="inventory__select-wrap">
            <span>{{ t("inventory.lifecycleLabel") }}</span>
            <select v-model="newLifecycle" class="inventory__select">
              <option value="Plan">Plan</option>
              <option value="PhaseIn">PhaseIn</option>
              <option value="Active">Active</option>
              <option value="PhaseOut">PhaseOut</option>
              <option value="EndOfLife">EndOfLife</option>
            </select>
          </label>
          <div class="inventory__create-attrs">
            <DynamicAttributesForm
              v-model="newAttributes"
              :meta-type="newType"
              :element-type-id="newElementTypeId || undefined"
              :definitions="attributeDefs"
              :attribute-sets="attributeSets"
            />
          </div>
          <OnyxButton :label="t('inventory.createAction')" type="submit" />
        </form>
      </OnyxCard>

      <p v-if="errorMessage" class="inventory__error">{{ errorMessage }}</p>

      <OnyxTable striped>
        <template #headline>
          <OnyxHeadline is="h1">{{ t("inventory.title", { count: totalItems }) }}</OnyxHeadline>
        </template>

        <!-- Top-right icon controls: Columns + Flat List / Tree List toggle -->
        <template #actions>
          <div class="inventory__view-actions">
            <button
              type="button"
              class="icon-toggle"
              :class="{ 'icon-toggle--active': showColumnEditor }"
              :title="t('inventory.configureColumns')"
              :aria-label="t('inventory.configureColumns')"
              @click="showColumnEditor = !showColumnEditor"
            >
              <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8">
                <rect x="3" y="4" width="5" height="16" rx="1" />
                <rect x="10" y="4" width="5" height="16" rx="1" />
                <rect x="17" y="4" width="4" height="16" rx="1" />
              </svg>
            </button>

            <div class="inventory__segmented" role="group" :aria-label="t('inventory.viewSwitchLabel')">
              <button
                type="button"
                class="icon-toggle"
                :class="{ 'icon-toggle--active': viewMode === 'list' }"
                :title="t('inventory.viewFlatList')"
                :aria-label="t('inventory.viewFlatList')"
                :aria-pressed="viewMode === 'list'"
                @click="setViewMode('list')"
              >
                <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
                  <line x1="4" y1="6" x2="20" y2="6" />
                  <line x1="4" y1="12" x2="20" y2="12" />
                  <line x1="4" y1="18" x2="20" y2="18" />
                </svg>
              </button>
              <button
                type="button"
                class="icon-toggle"
                :class="{ 'icon-toggle--active': viewMode === 'tree' }"
                :title="t('inventory.viewTreeList')"
                :aria-label="t('inventory.viewTreeList')"
                :aria-pressed="viewMode === 'tree'"
                @click="setViewMode('tree')"
              >
                <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="3" y="3" width="6" height="4" rx="1" />
                  <rect x="13" y="10" width="8" height="4" rx="1" />
                  <rect x="13" y="17" width="8" height="4" rx="1" />
                  <path d="M6 7v12h7M6 12h7" />
                </svg>
              </button>
            </div>
          </div>
        </template>

        <template #head>
          <tr>
            <th
              v-for="col in visibleColumns"
              :key="col.key"
              class="inventory__th-sortable"
              @click="toggleSort(col.key)"
            >
              <span>{{ columnLabel(col.key) }}</span>
              <span class="inventory__sort-ind">
                {{ sortBy === col.key ? (sortDir === "asc" ? "▲" : "▼") : "⇅" }}
              </span>
            </th>
          </tr>
        </template>

        <!-- Flat List Mode -->
        <template v-if="viewMode === 'list'">
          <tr
            v-for="item in items"
            :key="item.id"
            class="inventory__row"
            @click="router.push(`/inventory/${item.id}`)"
          >
            <td v-for="col in visibleColumns" :key="col.key">
              <strong v-if="col.key === 'name'">{{ item.name }}</strong>
              <OnyxTag
                v-else-if="col.key === 'lifecycle_phase'"
                :label="item.lifecycle_phase"
                :color="lifecycleColor(item.lifecycle_phase)"
              />
              <OnyxTag
                v-else-if="col.key === 'quality_seal' && item.quality_seal_status"
                :label="qualitySealLabel(item)"
                :color="qualitySealColor(item)"
              />
              <span v-else>{{ cellValue(item, col.key) }}</span>
            </td>
          </tr>
        </template>

        <!-- Hierarchy Tree List Mode -->
        <template v-else>
          <template v-for="row in flattenedTreeRows" :key="row.key">
            <tr
              v-if="row.kind === 'node' && row.node"
              class="inventory__row"
              @click="router.push(`/inventory/${row.node.component.id}`)"
            >
              <td v-for="(col, colIdx) in visibleColumns" :key="col.key">
                <div
                  v-if="colIdx === 0"
                  class="inventory__tree-cell"
                  :style="{ paddingLeft: `${row.depth * 1.5}rem` }"
                >
                  <button
                    v-if="row.node.has_children"
                    type="button"
                    class="inventory__expand-btn"
                    :aria-expanded="expandedIds.has(row.node.component.id)"
                    @click.stop="toggleExpand(row.node)"
                  >
                    {{ expandedIds.has(row.node.component.id) ? "▾" : "▸" }}
                  </button>
                  <span v-else class="inventory__expand-spacer" />
                  <strong>{{ col.key === "name" ? row.node.component.name : cellValue(row.node.component, col.key) }}</strong>
                  <OnyxTag
                    v-if="row.node.has_children"
                    :label="String(row.node.child_count)"
                    color="neutral"
                    density="compact"
                  />
                </div>
                <OnyxTag
                  v-else-if="col.key === 'lifecycle_phase'"
                  :label="row.node.component.lifecycle_phase"
                  :color="lifecycleColor(row.node.component.lifecycle_phase)"
                />
                <OnyxTag
                  v-else-if="col.key === 'quality_seal' && row.node.component.quality_seal_status"
                  :label="qualitySealLabel(row.node.component)"
                  :color="qualitySealColor(row.node.component)"
                />
                <span v-else>{{ cellValue(row.node.component, col.key) }}</span>
              </td>
            </tr>

            <tr v-else-if="row.kind === 'load-more' && row.parentId">
              <td :colspan="visibleColumns.length" :style="{ paddingLeft: `${row.depth * 1.5 + 1}rem` }">
                <OnyxButton
                  :label="t('inventory.loadMoreChildren', { loaded: row.loadedCount, total: row.totalCount })"
                  mode="plain"
                  density="compact"
                  @click="fetchTreeChildren(row.parentId, row.loadedCount ?? 0)"
                />
              </td>
            </tr>
          </template>
        </template>

        <template #empty>
          <OnyxEmpty>{{ t("inventory.empty") }}</OnyxEmpty>
        </template>

        <template #bottomLeft>
          <div class="inventory__paging-meta">
            <span>{{ pageRangeText }}</span>
            <select v-model.number="pageSize" class="inventory__select inventory__select--sm" @change="loadData(true)">
              <option :value="25">25 / {{ t("inventory.page") }}</option>
              <option :value="50">50 / {{ t("inventory.page") }}</option>
              <option :value="100">100 / {{ t("inventory.page") }}</option>
            </select>
          </div>
        </template>

        <template #pagination>
          <div ref="scrollSentinel" class="inventory__pagination">
            <OnyxButton
              v-if="hasMore"
              :label="t('inventory.loadMoreChildren', { loaded: loadedCount, total: totalItems })"
              mode="outline"
              density="compact"
              :loading="loading"
              @click="loadData(false)"
            />
          </div>
        </template>
      </OnyxTable>
    </div>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.inventory {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-lg);

  &__toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: var(--onyx-spacing-md);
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

    &--sm {
      height: 2rem;
    }
  }

  &__view-actions {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }

  &__segmented {
    display: inline-flex;
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    overflow: hidden;
  }

  &__th-sortable {
    cursor: pointer;
    user-select: none;
    white-space: nowrap;
  }

  &__sort-ind {
    margin-left: var(--onyx-spacing-3xs);
    font-size: 0.75rem;
    opacity: 0.7;
  }

  &__tree-cell {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-2xs);
  }

  &__expand-btn {
    width: 1.5rem;
    height: 1.5rem;
    border: none;
    background: transparent;
    color: var(--onyx-color-text-icons-neutral-intense);
    cursor: pointer;
    font-size: 0.9rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--onyx-radius-sm);

    &:hover {
      background: var(--onyx-color-base-background-tinted);
    }
  }

  &__expand-spacer {
    width: 1.5rem;
    display: inline-block;
  }

  &__paging-meta {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-sm);
    font-size: 0.85rem;
  }

  &__pagination {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }

  &__page-num {
    font-size: 0.875rem;
    min-width: 3.5rem;
    text-align: center;
  }

  &__create-form {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
    gap: var(--onyx-spacing-md);
    align-items: flex-end;
    margin-top: var(--onyx-spacing-sm);
  }

  &__create-attrs {
    grid-column: 1 / -1;
  }

  &__row {
    cursor: pointer;
  }

  &__error {
    color: var(--onyx-color-text-icons-danger-intense);
    margin: 0;
  }
}

.icon-toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.25rem;
  height: 2.25rem;
  border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
  border-radius: var(--onyx-radius-sm);
  background: var(--onyx-color-base-background-blank);
  color: var(--onyx-color-text-icons-neutral-intense);
  cursor: pointer;

  .inventory__segmented & {
    border: none;
    border-radius: 0;
  }

  &--active {
    background: var(--onyx-color-base-primary-100);
    color: var(--onyx-color-base-primary-500);
  }
}
</style>
