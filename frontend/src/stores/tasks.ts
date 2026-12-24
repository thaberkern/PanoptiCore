import { defineStore } from "pinia";
import { ref } from "vue";
import { tasksApi } from "@/api/tasks";
import { useAuthStore } from "@/stores/auth";

/** Number of open tasks for the sidebar. */
export const useTasksStore = defineStore("tasks", () => {
  const openCount = ref(0);

  async function refresh() {
    const token = useAuthStore().accessToken;
    if (!token) return;
    try {
      openCount.value = (await tasksApi.list(token, { scope: "mine", status: "open", limit: 1 })).total;
    } catch {
      // The count is only a hint, the task page shows errors.
    }
  }
  return { openCount, refresh };
});
