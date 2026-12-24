<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { iconArrowDown, iconArrowUp } from "@/assets/icons";
import { HButton, HIconButton, HTag } from "@/components/ui";
import type {
  AttributeDefinitionDTO,
  InventoryColumnConfigDTO,
  InventoryColumnDefDTO,
} from "@/api/client";

const props = defineProps<{
  mode: "admin" | "user";
  config: InventoryColumnConfigDTO;
  attributeDefs: AttributeDefinitionDTO[];
}>();

const emit = defineEmits<{
  save: [payload: Pick<InventoryColumnConfigDTO, "columns" | "default_sort_by" | "default_sort_dir">];
  reset: [];
  close: [];
}>();

const { t } = useI18n();

const fixedColumnMeta = computed<{ key: string; label: string }[]>(() => [
  { key: "name", label: t("inventory.colName") },
  { key: "type", label: t("inventory.colType") },
  { key: "element_type", label: t("admin.tabElementTypes") },
  { key: "lifecycle_phase", label: t("inventory.colLifecycle") },
  { key: "owner", label: t("inventory.colOwner") },
  { key: "owner_team", label: t("inventory.colOwnerTeam") },
  { key: "quality_seal", label: t("inventory.colQualitySeal") },
  { key: "tech_risk", label: t("tech.risk") },
  { key: "version", label: t("inventory.colVersion") },
  { key: "description", label: t("inventory.colDescription") },
  { key: "tags", label: "Tags" },
  { key: "updated_at", label: t("inventory.colUpdatedAt") },
  { key: "created_at", label: t("inventory.colCreatedAt") },
]);

const allAvailableColumns = computed<{ key: string; label: string }[]>(() => [
  ...fixedColumnMeta.value,
  ...props.attributeDefs.map((a) => ({ key: `attr:${a.key}`, label: a.label })),
]);

const labelByKey = computed(() => {
  const m = new Map<string, string>();
  for (const c of allAvailableColumns.value) m.set(c.key, c.label);
  return m;
});

const draftColumns = ref<InventoryColumnDefDTO[]>([]);
const draftSortBy = ref("updated_at");
const draftSortDir = ref<"asc" | "desc">("desc");

function syncFromProps() {
  const existing = new Map<string, boolean>();
  const ordered: InventoryColumnDefDTO[] = [];
  for (const col of props.config.columns) {
    if (labelByKey.value.has(col.key) && !existing.has(col.key)) {
      existing.set(col.key, true);
      ordered.push({ key: col.key, visible: col.visible });
    }
  }
  for (const avail of allAvailableColumns.value) {
    if (!existing.has(avail.key)) {
      ordered.push({ key: avail.key, visible: false });
    }
  }
  draftColumns.value = ordered;
  draftSortBy.value = props.config.default_sort_by || "updated_at";
  draftSortDir.value = props.config.default_sort_dir === "asc" ? "asc" : "desc";
}

watch([() => props.config, allAvailableColumns], syncFromProps, { immediate: true });

function move(idx: number, delta: number) {
  const target = idx + delta;
  if (target < 0 || target >= draftColumns.value.length) return;
  const copy = [...draftColumns.value];
  const [item] = copy.splice(idx, 1);
  copy.splice(target, 0, item);
  draftColumns.value = copy;
}

function handleSave() {
  const visibleCount = draftColumns.value.filter((c) => c.visible).length;
  if (visibleCount === 0) return;
  emit("save", {
    columns: draftColumns.value.map((c) => ({ key: c.key, visible: c.visible })),
    default_sort_by: draftSortBy.value,
    default_sort_dir: draftSortDir.value,
  });
}
</script>

<template>
  <section class="pc-section col-editor">
    <div class="pc-section__head">
      <div class="col-editor__title-wrap">
        <h3 class="pc-section__title">
          {{ mode === "admin" ? t("inventory.adminColumnsTitle") : t("inventory.userColumnsTitle") }}
        </h3>
        <HTag
          v-if="mode === 'user'"
          :label="config.is_custom ? t('inventory.customColumnsBadge') : t('inventory.defaultColumnsBadge')"
          :color="config.is_custom ? 'info' : 'neutral'"
        />
      </div>
      <button
        v-if="mode === 'user'"
        type="button"
        class="pc-icon-btn pc-icon-btn--ghost"
        :aria-label="t('common.close')"
        @click="emit('close')"
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
      </button>
    </div>

    <ol class="col-editor__list">
      <li v-for="(col, idx) in draftColumns" :key="col.key" class="col-editor__row" :class="{ 'is-hidden': !col.visible }">
        <label class="pc-check col-editor__check">
          <input v-model="col.visible" type="checkbox" :disabled="col.key === 'name'" />
          <span>{{ labelByKey.get(col.key) || col.key }}</span>
          <span class="pc-mono pc-muted col-editor__key">{{ col.key }}</span>
        </label>
        <div class="col-editor__order">
          <HIconButton :icon="iconArrowUp" :label="t('admin.moveUp')" :disabled="idx === 0" @click="move(idx, -1)" />
          <HIconButton
            :icon="iconArrowDown"
            :label="t('admin.moveDown')"
            :disabled="idx === draftColumns.length - 1"
            @click="move(idx, 1)"
          />
        </div>
      </li>
    </ol>

    <div class="pc-field-row">
      <label class="pc-field">
        <span>{{ t("inventory.defaultSortBy") }}</span>
        <select v-model="draftSortBy">
          <option v-for="c in allAvailableColumns" :key="c.key" :value="c.key">{{ c.label }}</option>
        </select>
      </label>
      <label class="pc-field">
        <span>{{ t("inventory.defaultSortDir") }}</span>
        <select v-model="draftSortDir">
          <option value="asc">{{ t("inventory.sortAsc") }}</option>
          <option value="desc">{{ t("inventory.sortDesc") }}</option>
        </select>
      </label>
    </div>

    <div class="pc-form-actions">
      <HButton
        v-if="mode === 'user' && config.is_custom"
        :label="t('inventory.resetToAdminDefault')"
        variant="secondary"
        @click="emit('reset')"
      />
      <HButton :label="t('admin.save')" @click="handleSave" />
    </div>
  </section>
</template>

<style scoped lang="scss">
.col-editor__title-wrap {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.col-editor__list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius);
  max-height: 24rem;
  overflow-y: auto;
}

.col-editor__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.2rem 0.4rem 0.2rem 0.75rem;

  & + & {
    border-top: 1px solid var(--border-subtle);
  }

  &.is-hidden .col-editor__check span:first-of-type {
    color: var(--muted);
  }
}

.col-editor__key {
  font-size: 0.72rem;
}

.col-editor__order {
  display: flex;
}
</style>
