<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import LevelTag from "@/components/technology/LevelTag.vue";
import { HButton, HInput, HTable, HTag } from "@/components/ui";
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
import PageHeader from "@/components/PageHeader.vue";
import { formatDate } from "@/utils/format";
import { LIFECYCLE_PHASES, lifecycleColor } from "@/utils/lifecycle";
import { vModalEscape } from "@/composables/vModalEscape";
import { useUserLabel } from "@/composables/useUserLabel";
import { useAuthStore } from "@/stores/auth";

const { t, locale } = useI18n();
const authStore = useAuthStore();
const userLabel = useUserLabel();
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
const selectedType = ref(typeof route.query.type === "string" ? route.query.type : "");
const advancedFilter = ref<AdvancedFilterDTO>({ combinator: "AND", rules: [] });
const loading = ref(false);
const errorMessage = ref("");

// Create Fact Sheet form
const showCreate = ref(false);
const createError = ref("");

function openCreate() {
  createError.value = "";
  if (selectedType.value) newType.value = selectedType.value;
  showCreate.value = true;
}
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
    case "owner_team":
      return t("inventory.colOwnerTeam");
    case "quality_seal":
      return t("inventory.colQualitySeal");
    case "tech_risk":
      return t("tech.risk");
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
    const def = attributeDefs.value.find((d) => d.key === colKey.slice(5));
    if (def?.field_type === "date") return formatDate(String(val), locale.value);
    return (Array.isArray(val) ? val : [val])
      .map((v) => def?.options.find((o) => o.value === v)?.label ?? String(v))
      .join(", ");
  }
  switch (colKey) {
    case "element_type":
      return (c.element_type_id && elementTypeLabelById.value.get(c.element_type_id)) || "—";
    case "owner":
      if (!c.owner_user) return "—";
      return userLabel(c.owner_user.display_name || c.owner_user.email, c.owner_user.inactive);
    case "owner_team":
      return c.owner_team_name || "—";
    case "quality_seal":
      return qualitySealLabel(c);
    case "tech_risk":
      return "—";
    case "version":
      return `v${c.version}`;
    case "tags":
      return c.tags?.length ? c.tags.join(", ") : "—";
    case "updated_at":
      return formatDate(c.updated_at, locale.value);
    case "created_at":
      return formatDate(c.created_at, locale.value);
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
      lifecycle_phase: newType.value === "Initiative" ? "Active" : newLifecycle.value,
      attributes: newAttributes.value,
      change_reason: "created via UI",
    });
    newName.value = "";
    newDescription.value = "";
    newAttributes.value = {};
    showCreate.value = false;
    await router.push(`/inventory/${created.id}`);
  } catch (err) {
    createError.value = err instanceof Error ? err.message : t("inventory.createFailed");
  }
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

const isEmpty = computed(
  () => !loading.value && (viewMode.value === "list" ? items.value : flattenedTreeRows.value).length === 0,
);

onBeforeUnmount(() => {
  observer?.disconnect();
  if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
});
</script>

<template>
  <div class="pc-page inventory">
    <PageHeader :title="t('inventory.pageTitle')" :count="totalItems">
      <template #actions>
        <button
          type="button"
          class="pc-icon-btn"
          :class="{ 'is-active': showColumnEditor }"
          :title="t('inventory.configureColumns')"
          :aria-label="t('inventory.configureColumns')"
          :aria-pressed="showColumnEditor"
          @click="showColumnEditor = !showColumnEditor"
        >
          <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8">
            <rect x="3" y="4" width="5" height="16" rx="1" />
            <rect x="10" y="4" width="5" height="16" rx="1" />
            <rect x="17" y="4" width="4" height="16" rx="1" />
          </svg>
        </button>

        <div class="pc-seg" role="group" :aria-label="t('inventory.viewSwitchLabel')">
          <button
            type="button"
            class="pc-seg__btn"
            :title="t('inventory.viewFlatList')"
            :aria-pressed="viewMode === 'list'"
            @click="setViewMode('list')"
          >
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <line x1="4" y1="6" x2="20" y2="6" />
              <line x1="4" y1="12" x2="20" y2="12" />
              <line x1="4" y1="18" x2="20" y2="18" />
            </svg>
            {{ t("inventory.viewList") }}
          </button>
          <button
            type="button"
            class="pc-seg__btn"
            :title="t('inventory.viewTreeList')"
            :aria-pressed="viewMode === 'tree'"
            @click="setViewMode('tree')"
          >
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <rect x="3" y="3" width="6" height="4" rx="1" />
              <rect x="13" y="10" width="8" height="4" rx="1" />
              <rect x="13" y="17" width="8" height="4" rx="1" />
              <path d="M6 7v12h7M6 12h7" />
            </svg>
            {{ t("inventory.viewTree") }}
          </button>
        </div>

        <HButton v-if="authStore.canEdit" :label="t('inventory.newAction')" @click="openCreate" />
      </template>
    </PageHeader>

    <AdvancedFilterBar
      v-model="advancedFilter"
      scope="inventory"
      :meta-types="metaTypes"
      :element-types="elementTypes"
      :attribute-defs="attributeDefs"
      @apply="loadData(true)"
    >
      <template #leading>
        <div class="pc-search">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
          </svg>
          <input
            v-model="searchQuery"
            type="search"
            :placeholder="t('inventory.searchPlaceholder')"
            :aria-label="t('inventory.searchLabel')"
            @input="onSearchInput"
            @keyup.enter="loadData(true)"
          />
        </div>

        <select v-model="selectedType" :aria-label="t('inventory.typeLabel')" @change="loadData(true)">
          <option value="">{{ t("inventory.allTypes") }}</option>
          <option v-for="mt in metaTypes" :key="mt.key" :value="mt.key">
            {{ mt.label }}
          </option>
        </select>
      </template>
    </AdvancedFilterBar>

    <InventoryColumnsEditor
      v-if="showColumnEditor"
      mode="user"
      :config="columnConfig"
      :attribute-defs="attributeDefs"
      @save="handleSaveUserColumns"
      @reset="handleResetUserColumns"
      @close="showColumnEditor = false"
    />

    <p v-if="errorMessage" class="pc-alert pc-alert--err">{{ errorMessage }}</p>

    <HTable class="inventory__table" :is-empty="isEmpty">
      <template #head>
        <tr>
          <th
            v-for="col in visibleColumns"
            :key="col.key"
            class="inventory__th-sortable"
            :class="[`inventory__col--${col.key}`, { 'is-sorted': sortBy === col.key }]"
            :aria-sort="sortBy === col.key ? (sortDir === 'asc' ? 'ascending' : 'descending') : 'none'"
          >
            <button type="button" class="inventory__sort-btn" @click="toggleSort(col.key)">
              {{ columnLabel(col.key) }}
              <span class="inventory__sort-ind" aria-hidden="true">
                {{ sortBy === col.key ? (sortDir === "asc" ? "↑" : "↓") : "↕" }}
              </span>
            </button>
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
          <td v-for="col in visibleColumns" :key="col.key" :class="`inventory__col--${col.key}`">
            <RouterLink v-if="col.key === 'name'" :to="`/inventory/${item.id}`" class="pc-name-link" @click.stop>
              {{ item.name }}
            </RouterLink>
            <HTag
              v-else-if="col.key === 'lifecycle_phase' && item.type !== 'Initiative'"
              :label="t(`lifecycle.${item.lifecycle_phase}`)"
              :color="lifecycleColor(item.lifecycle_phase)"
            />
            <LevelTag v-else-if="col.key === 'tech_risk' && item.tech_risk" :level="item.tech_risk.level" :accepted="item.tech_risk.accepted" />
            <HTag
              v-else-if="col.key === 'quality_seal' && item.quality_seal_status"
              :label="qualitySealLabel(item)"
              :color="qualitySealColor(item)"
            />
            <span v-else :title="col.key === 'description' ? item.description : undefined">{{ cellValue(item, col.key) }}</span>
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
            <td v-for="(col, colIdx) in visibleColumns" :key="col.key" :class="`inventory__col--${col.key}`">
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
                  :aria-label="t('inventory.showChildren', { name: row.node.component.name })"
                  @click.stop="toggleExpand(row.node)"
                >
                  {{ expandedIds.has(row.node.component.id) ? "▾" : "▸" }}
                </button>
                <span v-else class="inventory__expand-spacer" />
                <RouterLink v-if="col.key === 'name'" :to="`/inventory/${row.node.component.id}`" class="pc-name-link" @click.stop>
                  {{ row.node.component.name }}
                </RouterLink>
                <span v-else>{{ cellValue(row.node.component, col.key) }}</span>
                <HTag
                  v-if="row.node.has_children"
                  :label="String(row.node.child_count)"
                  color="neutral"
                />
              </div>
              <HTag
                v-else-if="col.key === 'lifecycle_phase' && row.node.component.type !== 'Initiative'"
                :label="t(`lifecycle.${row.node.component.lifecycle_phase}`)"
                :color="lifecycleColor(row.node.component.lifecycle_phase)"
              />
              <LevelTag v-else-if="col.key === 'tech_risk' && row.node.component.tech_risk" :level="row.node.component.tech_risk.level" :accepted="row.node.component.tech_risk.accepted" />
              <HTag
                v-else-if="col.key === 'quality_seal' && row.node.component.quality_seal_status"
                :label="qualitySealLabel(row.node.component)"
                :color="qualitySealColor(row.node.component)"
              />
              <span v-else :title="col.key === 'description' ? row.node.component.description : undefined">{{ cellValue(row.node.component, col.key) }}</span>
            </td>
          </tr>

          <tr v-else-if="row.kind === 'load-more' && row.parentId">
            <td :colspan="visibleColumns.length" :style="{ paddingLeft: `${row.depth * 1.5 + 1}rem` }">
              <HButton
                :label="t('inventory.loadMoreChildren', { loaded: row.loadedCount, total: row.totalCount })"
                variant="ghost"
                size="sm"
                @click="fetchTreeChildren(row.parentId, row.loadedCount ?? 0)"
              />
            </td>
          </tr>
        </template>
      </template>

      <template #empty>
        <div class="pc-empty inventory__empty">
          <p class="pc-empty__title">{{ t("inventory.emptyTitle") }}</p>
          <p class="pc-empty__text">{{ t("inventory.empty") }}</p>
        </div>
      </template>

      <template #footer>
        <div class="inventory__paging-meta">
          <span>{{ pageRangeText }}</span>
          <select v-model.number="pageSize" class="pc-input--sm" @change="loadData(true)">
            <option :value="25">25 / {{ t("inventory.page") }}</option>
            <option :value="50">50 / {{ t("inventory.page") }}</option>
            <option :value="100">100 / {{ t("inventory.page") }}</option>
          </select>
        </div>
        <div ref="scrollSentinel" class="inventory__pagination">
          <HButton
            v-if="hasMore"
            :label="t('inventory.loadMoreChildren', { loaded: loadedCount, total: totalItems })"
            variant="secondary"
            size="sm"
            :loading="loading"
            @click="loadData(false)"
          />
        </div>
      </template>
    </HTable>
  </div>

  <div v-if="showCreate" class="pc-modal-backdrop" @click.self="showCreate = false">
    <form
      v-modal-escape="() => (showCreate = false)"
      class="pc-modal pc-modal--wide"
      role="dialog"
      aria-modal="true"
      :aria-label="t('inventory.createTitle')"
      @submit.prevent="handleCreate"
    >
      <div class="pc-modal__head">
        <h2 class="pc-modal__title">{{ t("inventory.createTitle") }}</h2>
        <button type="button" class="pc-icon-btn pc-icon-btn--ghost" :aria-label="t('inventory.cancelAction')" @click="showCreate = false">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
        </button>
      </div>

      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("inventory.typeLabel") }}</span>
          <select v-model="newType">
            <option v-for="mt in metaTypes" :key="mt.key" :value="mt.key">
              {{ mt.label }}
            </option>
          </select>
        </label>
        <label v-if="availableElementTypes.length > 0" class="pc-field">
          <span>{{ t("admin.tabElementTypes") }} *</span>
          <select v-model="newElementTypeId" required>
            <option v-for="et in availableElementTypes" :key="et.id" :value="et.id">
              {{ et.label }}
            </option>
          </select>
        </label>
      </div>
      <HInput v-model="newName" :label="t('inventory.nameLabel')" required />
      <HInput v-model="newDescription" :label="t('inventory.descriptionLabel')" />
      <label v-if="newType !== 'Initiative'" class="pc-field">
        <span>{{ t("inventory.lifecycleLabel") }}</span>
        <select v-model="newLifecycle">
          <option v-for="lc in LIFECYCLE_PHASES" :key="lc" :value="lc">{{ t(`lifecycle.${lc}`) }}</option>
        </select>
      </label>
      <DynamicAttributesForm
        v-model="newAttributes"
        :meta-type="newType"
        :element-type-id="newElementTypeId || undefined"
        :definitions="attributeDefs"
        :attribute-sets="attributeSets"
      />
      <p v-if="createError" class="pc-alert pc-alert--err">{{ createError }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('inventory.cancelAction')" variant="secondary" @click="showCreate = false" />
        <HButton :label="t('inventory.createAction')" type="submit" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.inventory {
  &__th-sortable {
    padding: 0;
  }

  &__sort-btn {
    width: 100%;
    padding: 0.55rem 0.75rem;
    border: none;
    background: transparent;
    color: inherit;
    font: inherit;
    letter-spacing: inherit;
    text-align: left;
    text-transform: inherit;
    white-space: nowrap;
    cursor: pointer;

    &:hover,
    .is-sorted & {
      color: var(--foreground);
    }

    &:focus-visible {
      outline: none;
      box-shadow: inset var(--focus-ring);
    }
  }

  &__sort-ind {
    margin-left: 0.3rem;
    font-size: 0.75rem;
    opacity: 0.55;

    .is-sorted & {
      opacity: 1;
      color: var(--accent-text);
    }
  }

  &__table :deep(td) {
    white-space: nowrap;
  }

  /* The name stays visible while the other columns scroll. */
  &__col--name {
    position: sticky;
    left: 0;
    z-index: 1;
    max-width: 20rem;
    overflow: hidden;
    text-overflow: ellipsis;
    background: var(--surface);
    box-shadow: inset -1px 0 var(--border-subtle);
  }

  th.inventory__col--name {
    background: var(--surface-2);
  }

  &__row:hover &__col--name {
    background: linear-gradient(var(--hover), var(--hover)), var(--surface);
  }

  &__col--description {
    max-width: 18rem;
    color: var(--muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  &__tree-cell {
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }

  &__expand-btn {
    flex: none;
    width: 1.5rem;
    height: 1.5rem;
    border: none;
    background: transparent;
    color: var(--muted);
    cursor: pointer;
    font-size: 0.85rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: 6px;

    &:hover {
      background: var(--hover);
      color: var(--foreground);
    }
  }

  &__expand-spacer {
    flex: none;
    width: 1.5rem;
  }

  &__paging-meta {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    font-size: 0.8rem;
    color: var(--muted);
  }

  &__pagination {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  &__row {
    cursor: pointer;
  }

  &__empty {
    border: none;
  }
}
</style>
