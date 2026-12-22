<script setup lang="ts">
import { computed, useAttrs } from "vue";
import HField from "./HField.vue";

/** Labelled text input. Always emits strings, also for `type="number"`. */
defineOptions({ inheritAttrs: false });

withDefaults(
  defineProps<{
    modelValue?: string | number | null;
    label: string;
    type?: string;
    required?: boolean;
    hint?: string;
    error?: string;
  }>(),
  { modelValue: "", type: "text", hint: undefined, error: undefined },
);

const emit = defineEmits<{ "update:modelValue": [value: string] }>();

const attrs = useAttrs();
const inputAttrs = computed(() => {
  const { class: _class, style: _style, ...rest } = attrs;
  return rest;
});

function onInput(event: Event) {
  emit("update:modelValue", (event.target as HTMLInputElement).value);
}
</script>

<template>
  <HField
    v-slot="{ id, describedby, invalid }"
    :class="$attrs.class"
    :style="$attrs.style as string"
    :label="label"
    :required="required"
    :hint="hint"
    :error="error"
  >
    <input
      v-bind="inputAttrs"
      :id="id"
      class="pc-input"
      :type="type"
      :value="modelValue"
      :required="required"
      :aria-describedby="describedby"
      :aria-invalid="invalid || undefined"
      @input="onInput"
    />
  </HField>
</template>
