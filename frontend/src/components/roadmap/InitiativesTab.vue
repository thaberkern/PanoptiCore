<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";
import { type InitiativeDTO, roadmapApi } from "@/api/roadmap";
import InitiativeDialog from "@/components/roadmap/InitiativeDialog.vue";
import { HButton, HTable, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { useAuthStore } from "@/stores/auth";
import { formatDate } from "@/utils/format";
import { initiativeColor } from "@/utils/roadmap";

const { t, te, locale } = useI18n();
const router = useRouter();
const authStore = useAuthStore();
const { error, run } = useAction();
const initiatives = ref<InitiativeDTO[] | null>(null);
const isCreating = ref(false);
onMounted(() => run(async (token) => (initiatives.value = (await roadmapApi.get(token)).initiatives)));

/** Projects follow their program. */
const rows = computed(() => {
  const all = initiatives.value ?? [];
  const known = new Set(all.map((i) => i.id));
  const visit = (parent: string | null, indent: number): { item: InitiativeDTO; indent: number }[] =>
    indent > 5
      ? []
      : all
          .filter((i) => (i.parent_id && known.has(i.parent_id) ? i.parent_id : null) === parent)
          .flatMap((item) => [{ item, indent }, ...visit(item.id, indent + 1)]);
  return visit(null, 0);
});
const statusLabel = (status: string) => (te(`roadmap.statusValue.${status}`) ? t(`roadmap.statusValue.${status}`) : status);
</script>

<template>
  <div class="pc-page">
    <div v-if="authStore.canEdit" class="pc-toolbar">
      <span class="pc-toolbar__spacer" />
      <HButton :label="t('roadmap.newInitiative')" @click="isCreating = true" />
    </div>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <HTable v-if="rows.length > 0">
      <template #head>
        <tr>
          <th>{{ t("roadmap.initiative") }}</th>
          <th>{{ t("roadmap.status") }}</th>
          <th>{{ t("roadmap.start") }}</th>
          <th>{{ t("roadmap.end") }}</th>
          <th>{{ t("roadmap.owner") }}</th>
          <th>{{ t("roadmap.team") }}</th>
          <th>{{ t("roadmap.openChanges") }}</th>
        </tr>
      </template>
      <tr v-for="{ item, indent } in rows" :key="item.id">
        <td :style="{ paddingLeft: `${indent * 1.25 + 0.75}rem` }">
          <RouterLink :to="{ path: `/inventory/${item.id}`, query: { tab: 'roadmap' } }" class="pc-name-link">{{ item.name }}</RouterLink>
        </td>
        <td><HTag v-if="item.status" :label="statusLabel(item.status)" :color="initiativeColor(item.status)" /></td>
        <td>{{ formatDate(item.start, locale) }}</td>
        <td>{{ formatDate(item.end, locale) }}</td>
        <td>{{ item.owner || "—" }}</td>
        <td>{{ item.team || "—" }}</td>
        <td>
          {{ item.open_changes }}
          <HTag v-if="item.overdue_changes > 0" :label="`${t('roadmap.overdue')}: ${item.overdue_changes}`" color="danger" />
        </td>
      </tr>
    </HTable>
    <div v-else-if="initiatives" class="pc-empty">
      <p class="pc-empty__title">{{ t("roadmap.noInitiatives") }}</p>
      <p class="pc-empty__text">{{ t("roadmap.noInitiativesText") }}</p>
    </div>
    <InitiativeDialog
      v-if="isCreating"
      :initiatives="initiatives ?? []"
      @close="isCreating = false"
      @created="(id) => router.push({ path: `/inventory/${id}`, query: { tab: 'roadmap' } })"
    />
  </div>
</template>
