<script setup lang="ts">
import { useI18n } from "vue-i18n";
import type { ConflictDTO } from "@/api/roadmap";
import { formatDate } from "@/utils/format";

defineProps<{ conflicts: ConflictDTO[] }>();
const { t, locale } = useI18n();
</script>

<template>
  <ul class="conflicts">
    <li v-for="c in conflicts" :key="`${c.kind}${c.asset.id}${c.other.id}`">
      {{ t(`roadmap.conflict.${c.kind}`, { asset: c.asset.name, other: c.other.name, date: formatDate(c.date, locale) }) }}
    </li>
  </ul>
</template>

<style scoped lang="scss">
.conflicts {
  display: grid;
  gap: 0.35rem;
  margin: 0;
  padding: 0 0 0 1.1rem;
  font-size: 0.875rem;
}
</style>
