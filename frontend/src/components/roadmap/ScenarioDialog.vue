<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import { roadmapApi, type ScenarioDTO } from "@/api/roadmap";
import type { PersonDTO } from "@/api/tasks";
import { iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HInput } from "@/components/ui";
import UserPicker from "@/components/UserPicker.vue";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";
import { addDays, today } from "@/utils/roadmap";

/** Creates a scenario, optionally as a copy, or edits its basic data. */
const props = defineProps<{ scenario?: ScenarioDTO; copyOf?: ScenarioDTO }>();
const emit = defineEmits<{ close: []; saved: [scenario: ScenarioDTO] }>();

const { t } = useI18n();
const { busy, error, run } = useAction();
const source = props.scenario ?? props.copyOf;
const name = ref(props.copyOf ? t("roadmap.scenario.copyOf", { name: props.copyOf.name }) : (props.scenario?.name ?? ""));
const description = ref(source?.description ?? "");
const targetDate = ref(source?.target_date ?? "");
const editors = ref<PersonDTO[]>([...(props.scenario?.editors ?? [])]);
const editorId = ref("");

async function save() {
  let saved: ScenarioDTO | undefined;
  const input = { name: name.value, description: description.value, target_date: targetDate.value, editor_ids: editors.value.map((e) => e.id) };
  const ok = await run(async (token) => {
    saved = props.scenario
      ? await roadmapApi.updateScenario(token, props.scenario, input)
      : await roadmapApi.createScenario(token, { ...input, ...(props.copyOf && { copy_of: props.copyOf.id }) });
  });
  if (ok && saved) emit("saved", saved);
}
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('close')">
    <form v-modal-escape="() => emit('close')" class="pc-modal" role="dialog" aria-modal="true" aria-labelledby="scenario-title" @submit.prevent="save">
      <div class="pc-modal__head">
        <h2 id="scenario-title" class="pc-modal__title">{{ t(scenario ? "roadmap.scenario.edit" : "roadmap.scenario.new") }}</h2>
      </div>
      <HInput v-model="name" :label="t('roadmap.scenario.name')" maxlength="200" required />
      <HInput v-model="targetDate" type="date" :label="t('roadmap.scenario.targetDate')" :min="scenario ? undefined : addDays(today(), 1)" required />
      <label class="pc-field">
        <span>{{ t("roadmap.description") }}</span>
        <textarea v-model="description" rows="3" maxlength="5000" />
      </label>
      <div class="scenario-editors">
        <span v-if="editors.length > 0" class="pc-field-label">{{ t("roadmap.scenario.editors") }}</span>
        <div v-for="(e, i) in editors" :key="e.id">
          {{ e.name }}
          <HIconButton :icon="iconTrash" :label="t('common.delete')" tone="danger" @click="editors.splice(i, 1)" />
        </div>
        <UserPicker
          v-model="editorId"
          :label="t('roadmap.scenario.addEditor')"
          @picked="(user) => ((editorId = ''), user && !editors.some((e) => e.id === user.id) && editors.push({ id: user.id, name: user.display_name }))"
        />
      </div>
      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('close')" />
        <HButton :label="t('common.save')" type="submit" :loading="busy" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.scenario-editors {
  display: grid;
  gap: 0.4rem;
  font-size: 0.875rem;

  > div:not(:last-child) {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
}
</style>
