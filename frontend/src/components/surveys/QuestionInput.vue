<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { orgApi, type RefDTO } from "@/api/organization";
import type { FormQuestionDTO } from "@/api/tasks";
import UserPicker from "@/components/UserPicker.vue";
import { useAuthStore } from "@/stores/auth";
import { LIFECYCLE_PHASES } from "@/utils/lifecycle";

/** Input for the answer to one question. An empty answer is null. */
const props = defineProps<{ question: FormQuestionDTO; label: string; text?: string; disabled?: boolean }>();
const model = defineModel<unknown>({ required: true });
const { t } = useI18n();
const authStore = useAuthStore();
const teams = ref<RefDTO[]>([]);

const kind = computed(() => {
  const q = props.question;
  if (q.kind === "free") return q.answer_type;
  if (q.field_key === "owner_user_id") return "user";
  if (q.field_key === "description") return "textarea";
  if (!q.attribute) return "select";
  const type = q.attribute.field_type;
  return ({ radio: "select", checkbox: "yes_no" } as Record<string, string>)[type] ?? type;
});
const options = computed(() => {
  const q = props.question;
  if (q.kind === "free") return q.options.map((value) => ({ value, label: value }));
  if (q.field_key === "lifecycle_phase") return LIFECYCLE_PHASES.map((value) => ({ value, label: t(`lifecycle.${value}`) }));
  if (q.field_key === "owner_team_id") return teams.value.map((team) => ({ value: team.id, label: team.name }));
  return q.attribute?.options ?? [];
});
const asText = computed(() => (model.value === null || model.value === undefined ? "" : String(model.value)));
const list = computed(() => (Array.isArray(model.value) ? (model.value as string[]) : []));

onMounted(async () => {
  if (props.question.field_key !== "owner_team_id" || !authStore.accessToken) return;
  try {
    teams.value = (await orgApi.listTeams(authStore.accessToken)).items;
  } catch {
    // The current team stays selected.
  }
});

function setText(event: Event) {
  model.value = (event.target as HTMLInputElement).value || null;
}
function setNumber(event: Event) {
  const value = (event.target as HTMLInputElement).value;
  model.value = value === "" ? null : Number(value);
}
function setYesNo(event: Event) {
  const value = (event.target as HTMLSelectElement).value;
  model.value = value === "" ? null : value === "true";
}
function toggleOption(value: string, checked: boolean) {
  model.value = checked ? [...list.value, value] : list.value.filter((v) => v !== value);
}
</script>

<template>
  <UserPicker
    v-if="kind === 'user'"
    :model-value="asText"
    :label="label"
    :name="text"
    hide-label
    @update:model-value="model = $event || null"
  />
  <select v-else-if="kind === 'yes_no'" :value="asText" :aria-label="label" :disabled="disabled" @change="setYesNo">
    <option value="">—</option>
    <option value="true">{{ t("surveys.yes") }}</option>
    <option value="false">{{ t("surveys.no") }}</option>
  </select>
  <select v-else-if="kind === 'select' || kind === 'choice'" :value="asText" :aria-label="label" :disabled="disabled" @change="setText">
    <option value="">—</option>
    <option v-if="asText && !options.some((o) => o.value === asText)" :value="asText">{{ text || asText }}</option>
    <option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</option>
  </select>
  <div v-else-if="kind === 'multiselect'" class="question-options" role="group" :aria-label="label">
    <label v-for="o in options" :key="o.value" class="pc-check">
      <input
        type="checkbox"
        :checked="list.includes(o.value)"
        :disabled="disabled"
        @change="toggleOption(o.value, ($event.target as HTMLInputElement).checked)"
      />
      <span>{{ o.label }}</span>
    </label>
  </div>
  <input v-else-if="kind === 'number'" type="number" step="any" :value="asText" :aria-label="label" :disabled="disabled" @input="setNumber" />
  <input
    v-else-if="kind === 'date' || kind === 'url'"
    :type="kind"
    :value="asText"
    :aria-label="label"
    :disabled="disabled"
    @input="setText"
  />
  <textarea v-else rows="2" :value="asText" :aria-label="label" :disabled="disabled" @input="setText" />
</template>

<style scoped lang="scss">
.question-options {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem 1rem;
}
</style>
