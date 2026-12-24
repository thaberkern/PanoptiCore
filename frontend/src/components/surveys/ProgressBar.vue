<script setup lang="ts">
import { useI18n } from "vue-i18n";
import type { ProgressDTO } from "@/api/tasks";

defineProps<{ progress: ProgressDTO }>();
const { t } = useI18n();
</script>

<template>
  <div class="progress">
    <div class="progress__track" aria-hidden="true">
      <span :style="{ width: `${(progress.answered / Math.max(1, progress.total)) * 100}%` }" />
    </div>
    <small class="pc-muted">{{ t("surveys.answeredOf", { answered: progress.answered, total: progress.total }) }}</small>
  </div>
</template>

<style scoped lang="scss">
.progress {
  display: grid;
  gap: 0.25rem;
  min-width: 9rem;

  &__track {
    height: 0.4rem;
    overflow: hidden;
    border-radius: 999px;
    background: var(--surface-2);

    span {
      display: block;
      height: 100%;
      background: var(--accent);
    }
  }
}
</style>
