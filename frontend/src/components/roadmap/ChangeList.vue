<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { type AssetDTO, type PlannedChangeDTO, roadmapApi } from "@/api/roadmap";
import { getSmartRelationLabel } from "@/arm/relationLabels";
import { iconCheck, iconEdit, iconTrash } from "@/assets/icons";
import ChangeDialog from "@/components/roadmap/ChangeDialog.vue";
import CompleteDialog from "@/components/roadmap/CompleteDialog.vue";
import { HButton, HIconButton, HTable, HTag } from "@/components/ui";
import { confirmDelete } from "@/composables/confirmDelete";
import { useAction } from "@/composables/useAction";
import { formatDate } from "@/utils/format";

/** Planned changes of an initiative, a scenario or a Fact Sheet (then without `owner`). */
const props = defineProps<{
  changes: PlannedChangeDTO[];
  owner?: { kind: "initiatives" | "scenarios"; id: string; date?: string };
  canEdit: boolean;
}>();
const emit = defineEmits<{ changed: [] }>();

const { t, locale } = useI18n();
const { error, status, run } = useAction();
const editing = ref<{ change: PlannedChangeDTO | null } | null>(null);
const completing = ref<PlannedChangeDTO | null>(null);
const drafts = computed<AssetDTO[]>(() => props.changes.filter((c) => c.kind === "introduce" && c.draft_key).map((c) => c.asset));

function details(change: PlannedChangeDTO): string[] {
  const other = (r: PlannedChangeDTO["relations"][number]) => {
    const outgoing = r.source.id === change.asset.id;
    return `${getSmartRelationLabel(r.relation_type, outgoing ? "outgoing" : "incoming", locale.value)}: ${outgoing ? r.target.name : r.source.name}`;
  };
  return [
    ...(change.payload.type && change.draft_key ? [change.payload.type] : []),
    ...(change.kind === "change"
      ? Object.entries(change.payload.attributes ?? {}).map(([name, value]) => t("roadmap.attributeChange", { name, value: value === null ? "—" : String(value) }))
      : []),
    ...change.relations.map((r) => t(r.action === "add" ? "roadmap.relationsAdd" : "roadmap.relationsRemove", { relation: other(r) })),
    ...(change.description ? [change.description] : []),
  ];
}
function changed(message: string) {
  editing.value = null;
  completing.value = null;
  status.value = message;
  emit("changed");
}
async function remove(change: PlannedChangeDTO) {
  if (!(await confirmDelete(`${t(`roadmap.kind.${change.kind}`)}: ${change.asset.name}`))) return;
  if (await run((token) => roadmapApi.deleteChange(token, change))) changed(t("roadmap.deleted"));
}
async function confirmEntry(change: PlannedChangeDTO) {
  if (await run((token) => roadmapApi.updateChange(token, change, { confirm: true }))) changed(t("roadmap.saved"));
}
const isLive = (a: AssetDTO) => a.name !== "" && !a.id.startsWith("draft:");
</script>

<template>
  <div class="change-list">
    <div v-if="owner && canEdit" class="pc-toolbar">
      <span class="pc-toolbar__spacer" />
      <HButton :label="t('roadmap.addChange')" @click="editing = { change: null }" />
    </div>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>

    <HTable v-if="changes.length > 0">
      <template #head>
        <tr>
          <th>{{ t("roadmap.date") }}</th>
          <th>{{ t("roadmap.changes") }}</th>
          <th v-if="!owner">{{ t("roadmap.initiative") }}</th>
          <th>{{ t("roadmap.description") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="change in changes" :key="change.id">
        <td>
          {{ formatDate(change.effective_date, locale) }}
          <div><HTag v-if="change.overdue" :label="t('roadmap.overdue')" color="danger" /></div>
        </td>
        <td>
          <span class="pc-muted">{{ t(`roadmap.kind.${change.kind}`) }}</span>
          <div>
            <template v-for="(a, i) in [change.asset, ...change.successors]" :key="a.id">
              <template v-if="i > 0">{{ i === 1 ? " → " : ", " }}</template>
              <RouterLink v-if="isLive(a)" :to="{ path: `/inventory/${a.id}`, query: { tab: 'roadmap' } }" class="pc-name-link">{{ a.name }}</RouterLink>
              <strong v-else>{{ a.name || "—" }}</strong>
            </template>
          </div>
        </td>
        <td v-if="!owner">
          <RouterLink v-if="change.initiative" :to="{ path: `/inventory/${change.initiative.id}`, query: { tab: 'roadmap' } }" class="pc-name-link">{{ change.initiative.name }}</RouterLink>
        </td>
        <td>
          <div v-for="line in details(change)" :key="line" class="change-list__detail">{{ line }}</div>
          <template v-if="change.outdated">
            <HTag :label="t('roadmap.outdated')" color="warning" />
            <span class="pc-hint"> {{ t("roadmap.outdatedHint") }}</span>
          </template>
        </td>
        <td>
          <HTag v-if="change.done_at" :label="t('roadmap.done', { date: formatDate(change.done_at, locale) })" color="success" />
          <div v-else-if="canEdit" class="pc-row-actions">
            <HButton v-if="change.outdated && change.scenario_id && change.asset.name" :label="t('roadmap.confirmEntry')" variant="secondary" size="sm" @click="confirmEntry(change)" />
            <HIconButton v-if="change.initiative_id" :icon="iconCheck" :label="t('roadmap.complete')" @click="completing = change" />
            <HIconButton v-if="owner" :icon="iconEdit" :label="t('common.edit')" @click="editing = { change }" />
            <HIconButton v-if="owner" :icon="iconTrash" :label="t('common.delete')" tone="danger" @click="remove(change)" />
          </div>
        </td>
      </tr>
    </HTable>
    <div v-else class="pc-empty">
      <p class="pc-empty__title">{{ t("roadmap.noChanges") }}</p>
      <p v-if="owner" class="pc-empty__text">{{ t("roadmap.noChangesText") }}</p>
    </div>

    <ChangeDialog
      v-if="editing && owner"
      :owner="owner.kind"
      :owner-id="owner.id"
      :date="owner.date"
      :change="editing.change"
      :drafts="drafts.filter((d) => d.id !== editing?.change?.asset.id || editing.change.kind !== 'introduce')"
      @close="editing = null"
      @saved="changed(t('roadmap.saved'))"
    />
    <CompleteDialog v-if="completing" :change="completing" @close="completing = null" @done="changed(t('roadmap.completed', { name: completing.asset.name }))" />
  </div>
</template>

<style scoped lang="scss">
.change-list {
  display: grid;
  gap: 0.75rem;
  min-width: 0;

  &__detail {
    max-width: 32rem;
    overflow-wrap: anywhere;
  }
}
</style>
