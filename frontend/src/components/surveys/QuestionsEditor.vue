<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import type { AnswerType, QuestionInput, SurveyFieldDTO } from "@/api/tasks";
import { iconArrowDown, iconArrowUp, iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HInput, HTag } from "@/components/ui";
import { emptyQuestion } from "@/utils/tasks";

/** Step 4 of the survey editor: fields of the Fact Sheet and free questions. */
const props = defineProps<{ fields: SurveyFieldDTO[] }>();
const questions = defineModel<QuestionInput[]>({ required: true });
const { t, te } = useI18n();
const ANSWER_TYPES: AnswerType[] = ["yes_no", "choice", "number", "date", "text"];

const newField = ref("");
const unused = computed(() => props.fields.filter((f) => !questions.value.some((q) => q.field_key === f.key)));

function fieldName(key: string): string {
  if (te(`surveys.core.${key}`)) return t(`surveys.core.${key}`);
  return props.fields.find((f) => f.key === key)?.label ?? t("surveys.missingField");
}
function typesOf(key: string): string {
  const types = props.fields.find((f) => f.key === key)?.types ?? [];
  return types.length > 0 ? t("surveys.onlyTypes", { types: types.join(", ") }) : "";
}
function addField() {
  if (!newField.value) return;
  questions.value = [...questions.value, emptyQuestion("field", newField.value)];
  newField.value = "";
}
function update(index: number, change: Partial<QuestionInput>) {
  questions.value = questions.value.map((q, i) => (i === index ? { ...q, ...change } : q));
}
function move(index: number, by: number) {
  const next = [...questions.value];
  next.splice(index + by, 0, ...next.splice(index, 1));
  questions.value = next;
}
</script>

<template>
  <p v-if="questions.length === 0" class="pc-hint">{{ t("surveys.noQuestions") }}</p>
  <ol v-else class="questions">
    <li v-for="(q, index) in questions" :key="index" class="pc-section">
      <div class="pc-section__head">
        <div class="questions__title">
          <strong>{{ q.kind === "field" ? fieldName(q.field_key) : t("surveys.freeQuestion") }}</strong>
          <HTag v-if="typesOf(q.field_key)" :label="typesOf(q.field_key)" />
        </div>
        <div class="pc-row-actions">
          <HIconButton :icon="iconArrowUp" :label="t('surveys.moveUp')" :disabled="index === 0" @click="move(index, -1)" />
          <HIconButton :icon="iconArrowDown" :label="t('surveys.moveDown')" :disabled="index === questions.length - 1" @click="move(index, 1)" />
          <HIconButton :icon="iconTrash" :label="t('surveys.remove')" tone="danger" @click="questions = questions.filter((_, i) => i !== index)" />
        </div>
      </div>
      <div class="pc-field-row">
        <HInput
          :model-value="q.label"
          :label="t(q.kind === 'free' ? 'surveys.question' : 'surveys.fieldLabel')"
          maxlength="500"
          :required="q.kind === 'free'"
          @update:model-value="update(index, { label: $event })"
        />
        <label v-if="q.kind === 'free'" class="pc-field">
          <span>{{ t("surveys.answerType") }}</span>
          <select :value="q.answer_type" @change="update(index, { answer_type: ($event.target as HTMLSelectElement).value as AnswerType })">
            <option v-for="type in ANSWER_TYPES" :key="type" :value="type">{{ t(`surveys.types.${type}`) }}</option>
          </select>
        </label>
      </div>
      <label v-if="q.answer_type === 'choice'" class="pc-field">
        <span>{{ t("surveys.options") }}</span>
        <textarea
          rows="4"
          :value="q.options.join('\n')"
          @change="update(index, { options: ($event.target as HTMLTextAreaElement).value.split('\n').map((o) => o.trim()).filter(Boolean) })"
        />
      </label>
      <label class="pc-check">
        <input type="checkbox" :checked="q.required" @change="update(index, { required: ($event.target as HTMLInputElement).checked })" />
        <span>{{ t("surveys.required") }}</span>
      </label>
    </li>
  </ol>
  <div class="pc-toolbar">
    <select v-model="newField" :aria-label="t('surveys.addField')" @change="addField">
      <option value="">{{ t("surveys.addField") }}…</option>
      <option v-for="f in unused" :key="f.key" :value="f.key">
        {{ fieldName(f.key) }}{{ typesOf(f.key) ? ` (${typesOf(f.key)})` : "" }}
      </option>
    </select>
    <HButton :label="t('surveys.addFree')" variant="secondary" @click="questions = [...questions, emptyQuestion('free')]" />
  </div>
</template>

<style scoped lang="scss">
.questions {
  display: grid;
  gap: 0.75rem;
  margin: 0;
  padding: 0;
  list-style: none;

  &__title {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
}
</style>
