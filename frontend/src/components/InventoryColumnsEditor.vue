<script setup lang="ts">
import { iconArrowSmallDown, iconArrowSmallUp } from "@sit-onyx/icons";
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxIconButton, OnyxTag } from "sit-onyx";
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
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
  <OnyxCard class="col-editor">
    <div class="col-editor__header">
      <div class="col-editor__title-wrap">
        <OnyxHeadline is="h2">
          {{ mode === "admin" ? t("inventory.adminColumnsTitle") : t("inventory.userColumnsTitle") }}
        </OnyxHeadline>
        <OnyxTag
          v-if="mode === 'user'"
          :label="config.is_custom ? t('inventory.customColumnsBadge') : t('inventory.defaultColumnsBadge')"
          :color="config.is_custom ? 'info' : 'neutral'"
          density="compact"
        />
      </div>
      <OnyxButton v-if="mode === 'user'" :label="t('inventory.cancelAction')" mode="plain" density="compact" @click="emit('close')" />
    </div>

    <div class="col-editor__list">
      <div v-for="(col, idx) in draftColumns" :key="col.key" class="col-editor__row">
        <label class="col-editor__check">
          <input v-model="col.visible" type="checkbox" :disabled="col.key === 'name'" />
          <strong>{{ labelByKey.get(col.key) || col.key }}</strong>
          <code>{{ col.key }}</code>
        </label>
        <div class="col-editor__order">
          <OnyxIconButton
            :icon="iconArrowSmallUp"
            :label="t('admin.moveUp')"
            color="neutral"
            density="compact"
            :disabled="idx === 0"
            @click="move(idx, -1)"
          />
          <OnyxIconButton
            :icon="iconArrowSmallDown"
            :label="t('admin.moveDown')"
            color="neutral"
            density="compact"
            :disabled="idx === draftColumns.length - 1"
            @click="move(idx, 1)"
          />
        </div>
      </div>
    </div>

    <div class="col-editor__sort">
      <label class="col-editor__field">
        <span>{{ t("inventory.defaultSortBy") }}</span>
        <select v-model="draftSortBy" class="col-editor__select">
          <option v-for="c in allAvailableColumns" :key="c.key" :value="c.key">{{ c.label }}</option>
        </select>
      </label>
      <label class="col-editor__field">
        <span>{{ t("inventory.defaultSortDir") }}</span>
        <select v-model="draftSortDir" class="col-editor__select">
          <option value="asc">ASC (A → Z)</option>
          <option value="desc">DESC (Z → A)</option>
        </select>
      </label>
    </div>

    <div class="col-editor__actions">
      <OnyxButton :label="t('admin.save')" @click="handleSave" />
      <OnyxButton
        v-if="mode === 'user' && config.is_custom"
        :label="t('inventory.resetToAdminDefault')"
        mode="outline"
        color="danger"
        @click="emit('reset')"
      />
    </div>
  </OnyxCard>
</template>

<style scoped lang="scss">
.col-editor {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-md);

  &__header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: var(--onyx-spacing-sm);
  }

  &__title-wrap {
    display: flex;
    align-items: center;
    gap: var(--onyx-spacing-xs);
  }

  &__list {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(18rem, 1fr));
    gap: var(--onyx-spacing-2xs);
  }

  &__row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: var(--onyx-spacing-xs);
    padding: var(--onyx-spacing-2xs) var(--onyx-spacing-xs);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
  }

  &__check {
    display: inline-flex;
    align-items: center;
    gap: var(--onyx-spacing-2xs);
    font-size: 0.85rem;
    cursor: pointer;

    code {
      font-size: 0.75rem;
      color: var(--onyx-color-text-icons-neutral-medium);
    }
  }

  &__order {
    display: flex;
    gap: var(--onyx-spacing-3xs);
  }

  &__sort {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-md);
  }

  &__field {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-3xs);
    font-size: 0.875rem;
  }

  &__select {
    height: 2.25rem;
    padding: 0 var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &__actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-xs);
  }
}
</style>
