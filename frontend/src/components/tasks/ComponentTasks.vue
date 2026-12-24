<script setup lang="ts">
import { ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { type TaskDTO, tasksApi } from "@/api/tasks";
import type { TechAssetDTO } from "@/api/technology";
import TaskFormDialog from "@/components/tasks/TaskFormDialog.vue";
import { HButton } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { useAuthStore } from "@/stores/auth";
import { useTasksStore } from "@/stores/tasks";
import { formatDate } from "@/utils/format";
import { taskTitle } from "@/utils/tasks";

/** Open tasks of a Fact Sheet. `version` reloads them after changes. */
const props = defineProps<{ component: TechAssetDTO; version: number }>();
const { t, locale } = useI18n();
const authStore = useAuthStore();
const tasksStore = useTasksStore();
const { status, run } = useAction();
const tasks = ref<TaskDTO[]>([]);
const isCreating = ref(false);

async function load(token: string) {
  tasks.value = (await tasksApi.list(token, { component: props.component.id, status: "open", limit: 50 })).items;
  void tasksStore.refresh();
}
watch([() => props.component.id, () => props.version], () => run(load), { immediate: true });

function onSaved(message: string) {
  isCreating.value = false;
  void run(load, message);
}
</script>

<template>
  <section v-if="tasks.length > 0 || authStore.canEdit" class="pc-section">
    <h2 class="pc-section__title">{{ t("tasks.onFactSheet") }}</h2>
    <p v-if="status" class="pc-hint" role="status">{{ status }}</p>
    <ul v-if="tasks.length > 0" class="component-tasks">
      <li v-for="task in tasks" :key="task.id">
        {{ taskTitle(task) }}
        <span class="pc-muted">
          {{ [task.assignee?.name, task.due_on && formatDate(task.due_on, locale)].filter(Boolean).join(" · ") }}
        </span>
      </li>
    </ul>
    <HButton v-if="authStore.canEdit" :label="t('tasks.new')" variant="secondary" size="sm" @click="isCreating = true" />
    <TaskFormDialog v-if="isCreating" :task="null" :component="component" @close="isCreating = false" @saved="onSaved" />
  </section>
</template>

<style scoped lang="scss">
.component-tasks {
  display: grid;
  gap: 0.5rem;
  margin: 0;
  padding: 0;
  font-size: 0.85rem;
  list-style: none;

  span {
    display: block;
    font-size: 0.78rem;
  }
}
</style>
