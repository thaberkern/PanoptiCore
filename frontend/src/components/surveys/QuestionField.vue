<script setup lang="ts">
import { computed, useId } from "vue";
import { useI18n } from "vue-i18n";
import type { FormQuestionDTO } from "@/api/tasks";
import QuestionInput from "@/components/surveys/QuestionInput.vue";
import { answerText, questionLabel } from "@/utils/tasks";

/** One question for one Fact Sheet, with its current value and "I don't know". */
const props = defineProps<{
  question: FormQuestionDTO;
  current: unknown;
  currentText?: string;
  compact?: boolean;
  disabled?: boolean;
}>();
const value = defineModel<unknown>("value", { required: true });
const isUnknown = defineModel<boolean>("unknown", { required: true });
const reason = defineModel<string>("reason", { required: true });

const { t } = useI18n();
const id = useId();
const label = computed(() => questionLabel(props.question));
const isChanged = computed(
  () => props.question.kind === "field" && JSON.stringify(value.value ?? null) !== JSON.stringify(props.current ?? null),
);
</script>

<template>
  <div class="question" role="group" :aria-labelledby="id">
    <span :id="id" class="question__label" :class="{ 'pc-sr-only': compact }">
      {{ label }} <span v-if="question.required" class="question__required">*</span>
    </span>
    <QuestionInput v-if="!isUnknown" v-model="value" :question="question" :label="label" :text="currentText" :disabled="disabled" />
    <input v-else v-model="reason" type="text" maxlength="2000" :placeholder="t('surveys.unknownReason')" :aria-label="t('surveys.unknownReason')" />
    <small v-if="isChanged && !isUnknown" class="pc-muted">
      {{ t("surveys.current", { value: answerText(currentText ?? "", question) || t("surveys.emptyValue") }) }}
    </small>
    <label class="pc-check question__unknown">
      <input v-model="isUnknown" type="checkbox" :disabled="disabled" />
      <span>{{ t("surveys.unknown") }}</span>
    </label>
  </div>
</template>

<style scoped lang="scss">
.question {
  display: grid;
  gap: 0.35rem;
  align-content: start;
  min-width: 0;

  &__label {
    font-size: 0.8rem;
    font-weight: 500;
  }

  &__required {
    color: var(--neg-text);
  }

  &__unknown {
    color: var(--muted);
    font-size: 0.78rem;
  }
}
</style>
