<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";
import { HTable } from "@/components/ui";
import type { TeamOverviewDTO } from "@/api/organization";

const props = defineProps<{ teams: TeamOverviewDTO[] }>();
const emit = defineEmits<{ open: [employeeId: string] }>();

const { t } = useI18n();
const router = useRouter();
const query = ref("");

const visibleTeams = computed(() => {
  const q = query.value.trim().toLowerCase();
  return q ? props.teams.filter((x) => x.name.toLowerCase().includes(q)) : props.teams;
});
const factSheet = (team: TeamOverviewDTO) => ({ path: `/inventory/${team.id}`, query: { tab: "members" } });
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <div class="pc-search">
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="11" cy="11" r="8" />
          <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
        </svg>
        <input v-model="query" type="search" :placeholder="t('org.searchTeams')" :aria-label="t('org.searchTeams')" />
      </div>
    </div>
    <HTable :is-empty="visibleTeams.length === 0">
      <template #head>
        <tr>
          <th>{{ t("org.team") }}</th>
          <th>{{ t("org.lead") }}</th>
          <th>{{ t("org.members") }}</th>
          <th>{{ t("org.products") }}</th>
          <th>{{ t("org.domain") }}</th>
        </tr>
      </template>
      <tr v-for="team in visibleTeams" :key="team.id" class="pc-row-link" @click="router.push(factSheet(team))">
        <td><RouterLink :to="factSheet(team)" class="pc-name-link" @click.stop>{{ team.name }}</RouterLink></td>
        <td>
          <button v-if="team.lead" type="button" class="teams__lead pc-name-link" @click.stop="emit('open', team.lead.id)">{{ team.lead.name }}</button>
          <span v-else class="pc-muted">{{ t("org.noLead") }}</span>
        </td>
        <td>
          {{ team.home_members }}
          <span v-if="team.other_members" class="pc-muted">{{ t("org.furtherMembers", { count: team.other_members }) }}</span>
        </td>
        <td>{{ team.products.map((x) => x.name).join(", ") || "—" }}</td>
        <td>{{ team.domains.map((x) => x.name).join(", ") || "—" }}</td>
      </tr>
      <template #empty>
        <p class="pc-empty pc-empty__text">{{ t("org.emptyTeams") }}</p>
      </template>
    </HTable>
  </div>
</template>

<style scoped lang="scss">
.teams__lead {
  padding: 0;
  border: none;
  background: none;
  font: inherit;
  cursor: pointer;
}
</style>
