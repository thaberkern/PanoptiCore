<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { apiClient, type RelationDTO } from "@/api/client";
import { type PlannedChangeDTO, roadmapApi } from "@/api/roadmap";
import { getSmartRelationLabel } from "@/arm/relationLabels";
import { HButton, HInput } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";
import { today } from "@/utils/roadmap";

/** Applies a planned change to the live Fact Sheets. */
const props = defineProps<{ change: PlannedChangeDTO }>();
const emit = defineEmits<{ close: []; done: [] }>();

const { t, locale } = useI18n();
const { busy, error, run } = useAction();
const { asset, kind, successors } = props.change;
const doneOn = ref(props.change.effective_date < today() ? props.change.effective_date : today());
const relations = ref<(RelationDTO & { move: boolean; to: string })[]>([]);
const loaded = ref(false);

onMounted(() => {
  if (kind !== "replace") return;
  void run(async (token) => {
    const detail = await apiClient.getComponent(token, asset.id);
    relations.value = detail.relations.map((r) => ({ ...r, move: true, to: successors[0].id }));
    loaded.value = true;
  });
});

function relationText(r: RelationDTO): string {
  const outgoing = r.source_id === asset.id;
  return `${getSmartRelationLabel(r.relation_type, outgoing ? "outgoing" : "incoming", locale.value)}: ${outgoing ? r.target_name : r.source_name}`;
}
async function complete() {
  const moves = relations.value.filter((r) => r.move).map((r) => ({ relation_id: r.id, successor_id: r.to }));
  if (await run((token) => roadmapApi.completeChange(token, props.change, { done_on: doneOn.value, relations: moves }))) emit("done");
}
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('close')">
    <form v-modal-escape="() => emit('close')" class="pc-modal" role="dialog" aria-modal="true" aria-labelledby="complete-title" @submit.prevent="complete">
      <div class="pc-modal__head">
        <h2 id="complete-title" class="pc-modal__title">{{ t("roadmap.complete") }}</h2>
      </div>
      <p v-if="kind === 'change'">{{ t("roadmap.completeChange", { name: asset.name }) }}</p>
      <template v-else>
        <p>{{ t("roadmap.completeText", { name: asset.name, phase: t(`lifecycle.${kind === "introduce" ? "Active" : "EndOfLife"}`) }) }}</p>
        <p v-if="successors.length > 0">{{ t("roadmap.completeSuccessor", { names: successors.map((s) => s.name).join(", ") }) }}</p>
      </template>
      <HInput v-model="doneOn" type="date" :label="t('roadmap.doneOn')" :max="today()" required />
      <template v-if="kind === 'replace' && loaded">
        <p v-if="relations.length === 0" class="pc-hint">{{ t("roadmap.noRelations", { name: asset.name }) }}</p>
        <fieldset v-else class="complete__relations">
          <legend>{{ t("roadmap.moveRelations") }}</legend>
          <div v-for="r in relations" :key="r.id" class="complete__relation">
            <label class="pc-check"><input v-model="r.move" type="checkbox" /> {{ relationText(r) }}</label>
            <select v-if="successors.length > 1 && r.move" v-model="r.to" :aria-label="t('roadmap.successors')">
              <option v-for="s in successors" :key="s.id" :value="s.id">{{ s.name }}</option>
            </select>
          </div>
          <p class="pc-hint">{{ t("roadmap.moveHint", { name: asset.name }) }}</p>
        </fieldset>
      </template>
      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('close')" />
        <HButton :label="t('roadmap.complete')" type="submit" :loading="busy" :disabled="kind === 'replace' && !loaded" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.complete {
  &__relations {
    display: grid;
    gap: 0.5rem;
    margin: 0;
    padding: 0;
    border: 0;

    legend {
      margin-bottom: 0.5rem;
      font-size: 0.875rem;
      font-weight: 500;
    }
  }

  &__relation {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
}
</style>
