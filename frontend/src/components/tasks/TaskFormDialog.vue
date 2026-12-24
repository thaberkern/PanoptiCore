<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import { type TaskDTO, tasksApi } from "@/api/tasks";
import type { TechAssetDTO } from "@/api/technology";
import { HButton, HInput } from "@/components/ui";
import UserPicker from "@/components/UserPicker.vue";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";

const props = defineProps<{ task: TaskDTO | null; component?: TechAssetDTO; title?: string }>();
const emit = defineEmits<{ close: []; saved: [message: string] }>();

const { t } = useI18n();
const { busy, error, run } = useAction();
const title = ref(props.task?.title ?? props.title ?? "");
const description = ref(props.task?.description ?? "");
const assignee = ref(props.task?.assignee?.id ?? "");
const dueOn = ref(props.task?.due_on ?? "");
const factSheet = props.task?.component ?? props.component;

async function save(cancel = false) {
  const task = props.task;
  const input = {
    title: title.value,
    description: description.value,
    assignee_user_id: assignee.value,
    due_on: dueOn.value,
    ...(props.component && { component_id: props.component.id }),
  };
  const ok = await run((token) => {
    if (!task) return tasksApi.create(token, input);
    return tasksApi.update(token, task.id, cancel ? { status: "Cancelled", version: task.version } : { ...input, version: task.version });
  });
  if (ok) emit("saved", t(task ? "tasks.saved" : "tasks.created"));
}
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('close')">
    <form
      v-modal-escape="() => emit('close')"
      class="pc-modal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="task-dialog-title"
      @submit.prevent="save()"
    >
      <div class="pc-modal__head">
        <h2 id="task-dialog-title" class="pc-modal__title">{{ t(task ? "tasks.edit" : "tasks.new") }}</h2>
      </div>
      <p v-if="factSheet" class="pc-hint">{{ t("tasks.factSheet") }}: {{ factSheet.name }}</p>
      <HInput v-model="title" :label="t('tasks.name')" maxlength="300" required />
      <label class="pc-field">
        <span>{{ t("tasks.description") }}</span>
        <textarea v-model="description" rows="3" maxlength="5000" />
      </label>
      <UserPicker v-model="assignee" :label="t('tasks.assignee')" :name="task?.assignee?.name" required />
      <HInput v-model="dueOn" type="date" :label="t('tasks.dueOn')" />
      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
      <div class="pc-form-actions">
        <HButton v-if="task?.status === 'Open'" class="task-cancel" :label="t('tasks.cancel')" variant="ghost" @click="save(true)" />
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('close')" />
        <HButton :label="t('common.save')" type="submit" :loading="busy" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.task-cancel {
  margin-right: auto;
}
</style>
