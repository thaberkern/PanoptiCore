<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import type { TaskDTO } from "@/api/tasks";
import { iconCheck, iconEdit } from "@/assets/icons";
import { HButton, HIconButton, HTable, HTag } from "@/components/ui";
import { useAuthStore } from "@/stores/auth";
import { formatDate } from "@/utils/format";
import { taskLink, taskTitle } from "@/utils/tasks";

defineProps<{ tasks: TaskDTO[]; loading?: boolean; showPeople?: boolean }>();
const emit = defineEmits<{ toggle: [task: TaskDTO]; edit: [task: TaskDTO] }>();
const { t, locale } = useI18n();
const authStore = useAuthStore();

const isMine = (task: TaskDTO) => task.assignee?.id === authStore.principal?.userId;
const canEdit = (task: TaskDTO) =>
  task.source === "manual" && (authStore.canDelete || (authStore.canEdit && task.creator?.id === authStore.principal?.userId));
</script>

<template>
  <HTable :is-empty="tasks.length === 0 && !loading">
    <template #head>
      <tr>
        <th>{{ t("tasks.task") }}</th>
        <th>{{ t("tasks.dueOn") }}</th>
        <th v-if="showPeople">{{ t("tasks.assignee") }}</th>
        <th>{{ t("tasks.creator") }}</th>
        <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
      </tr>
    </template>
    <tr v-for="task in tasks" :key="task.id">
      <td>
        <div class="task__title">
          <RouterLink v-if="taskLink(task)" :to="taskLink(task)!" class="pc-name-link">{{ taskTitle(task) }}</RouterLink>
          <strong v-else>{{ taskTitle(task) }}</strong>
          <HTag v-if="task.source !== 'manual'" :label="t(`tasks.source.${task.source}`)" />
          <HTag v-if="task.status !== 'Open'" :label="t(`tasks.status.${task.status}`)" :color="task.status === 'Done' ? 'success' : 'neutral'" />
        </div>
        <p v-if="task.description" class="pc-muted task__text">{{ task.description }}</p>
        <span v-if="task.source === 'manual' && task.component" class="pc-muted">{{ task.component.name }}</span>
      </td>
      <td>
        <span v-if="task.overdue" class="task__overdue">{{ t("tasks.overdue", { date: formatDate(task.due_on, locale) }) }}</span>
        <template v-else>{{ task.due_on ? formatDate(task.due_on, locale) : "—" }}</template>
      </td>
      <td v-if="showPeople">{{ task.assignee?.name ?? "—" }}</td>
      <td>{{ task.creator?.name ?? "PanoptiCore" }}</td>
      <td>
        <div v-if="task.source === 'manual'" class="pc-row-actions">
          <HIconButton v-if="canEdit(task)" :icon="iconEdit" :label="t('tasks.edit')" @click="emit('edit', task)" />
          <template v-if="canEdit(task) || isMine(task)">
            <HIconButton v-if="task.status === 'Open'" :icon="iconCheck" :label="t('tasks.complete')" @click="emit('toggle', task)" />
            <HButton v-else :label="t('tasks.reopen')" variant="ghost" size="sm" @click="emit('toggle', task)" />
          </template>
        </div>
      </td>
    </tr>
    <template #empty>
      <p class="pc-empty pc-empty__text">{{ t("tasks.empty") }}</p>
    </template>
  </HTable>
</template>

<style scoped lang="scss">
.task {
  &__title {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 0.5rem;
  }

  &__text {
    margin: 0.2rem 0 0;
    white-space: pre-line;
  }

  &__overdue {
    color: var(--neg-text);
    font-weight: 500;
  }
}
</style>
