<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { type TaskDTO, tasksApi } from "@/api/tasks";
import TaskFormDialog from "@/components/tasks/TaskFormDialog.vue";
import TaskList from "@/components/tasks/TaskList.vue";
import { HButton } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { useAuthStore } from "@/stores/auth";
import { useTasksStore } from "@/stores/tasks";
import { taskTitle } from "@/utils/tasks";

const { t } = useI18n();
const authStore = useAuthStore();
const tasksStore = useTasksStore();
const { busy, error, status, run } = useAction();

const filter = ref("open");
const filters = computed(() => ["open", "overdue", "done", "created", ...(authStore.canDelete ? ["unassigned"] : [])]);
const items = ref<TaskDTO[]>([]);
const total = ref(0);
const editing = ref<{ task: TaskDTO | null } | null>(null);

async function load(token: string, more = false) {
  const own = ["open", "overdue", "done"].includes(filter.value);
  const page = await tasksApi.list(token, {
    scope: own ? "mine" : filter.value,
    ...(own && { status: filter.value }),
    limit: 50,
    offset: more ? items.value.length : 0,
  });
  items.value = more ? [...items.value, ...page.items] : page.items;
  total.value = page.total;
  void tasksStore.refresh();
}
onMounted(() => run((token) => load(token)));
watch(filter, () => run((token) => load(token)));

function toggle(task: TaskDTO) {
  const done = task.status === "Open";
  return run(
    async (token) => {
      await tasksApi.update(token, task.id, { status: done ? "Done" : "Open", version: task.version });
      await load(token);
    },
    done ? t("tasks.completed", { name: taskTitle(task) }) : t("tasks.saved"),
  );
}
function onSaved(message: string) {
  editing.value = null;
  void run((token) => load(token), message);
}
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <div class="pc-seg" role="group" :aria-label="t('tasks.mine')">
        <button v-for="f in filters" :key="f" type="button" class="pc-seg__btn" :aria-pressed="filter === f" @click="filter = f">
          {{ t(`tasks.filter.${f}`) }}
        </button>
      </div>
      <span class="pc-toolbar__spacer" />
      <HButton v-if="authStore.canEdit" :label="t('tasks.new')" @click="editing = { task: null }" />
    </div>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <TaskList
      :tasks="items"
      :loading="busy"
      :show-people="filter === 'created' || filter === 'unassigned'"
      @toggle="toggle"
      @edit="editing = { task: $event }"
    />
    <div v-if="items.length < total">
      <HButton
        :label="t('inventory.loadMoreChildren', { loaded: items.length, total })"
        variant="secondary"
        size="sm"
        :loading="busy"
        @click="run((token) => load(token, true))"
      />
    </div>
    <TaskFormDialog v-if="editing" :task="editing.task" @close="editing = null" @saved="onSaved" />
  </div>
</template>
