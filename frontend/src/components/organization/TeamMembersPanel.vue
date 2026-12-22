<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { iconTrash } from "@/assets/icons";
import { HIconButton, HTable, HTag } from "@/components/ui";
import { ApiError } from "@/api/client";
import { type EmployeeDTO, orgApi, type TeamMembersDTO, type TeamMembersInput } from "@/api/organization";
import { orgError } from "@/organization/errors";
import { useAuthStore } from "@/stores/auth";
import EmployeePicker from "./EmployeePicker.vue";

/** Tab "Members" of a team Fact Sheet. Every change is saved at once. */
const props = defineProps<{ teamId: string }>();

const { t } = useI18n();
const authStore = useAuthStore();
const team = ref<TeamMembersDTO | null>(null);
const saving = ref(false);
const error = ref("");

const isHome = (e: EmployeeDTO) => e.teams.some((x) => x.id === props.teamId && x.is_home);
const members = computed(() =>
  [...(team.value?.members ?? [])].sort((a, b) => Number(isHome(b)) - Number(isHome(a)) || a.name.localeCompare(b.name)),
);

async function load() {
  if (!authStore.accessToken) return;
  try {
    team.value = await orgApi.getTeamMembers(authStore.accessToken, props.teamId);
  } catch (err) {
    error.value = orgError(err);
  }
}
onMounted(load);

async function save(change: Partial<TeamMembersInput>) {
  if (!authStore.accessToken || !team.value || saving.value) return;
  saving.value = true;
  error.value = "";
  try {
    team.value = await orgApi.setTeamMembers(authStore.accessToken, props.teamId, {
      lead_id: team.value.lead?.id ?? null,
      members: currentMembers(),
      revision: team.value.revision,
      ...change,
    });
  } catch (err) {
    error.value = orgError(err);
    if (err instanceof ApiError && err.code === "VERSION_CONFLICT") await load();
  } finally {
    saving.value = false;
  }
}

function currentMembers(): TeamMembersInput["members"] {
  return (team.value?.members ?? []).map((e) => ({ employee_id: e.id, is_home: isHome(e) }));
}

function add(e: EmployeeDTO | null) {
  if (e) void save({ members: [...currentMembers(), { employee_id: e.id, is_home: e.teams.length === 0 }] });
}

function remove(id: string) {
  void save({ members: currentMembers().filter((m) => m.employee_id !== id) });
}

function setHome(id: string, home: boolean) {
  void save({ members: currentMembers().map((m) => (m.employee_id === id ? { ...m, is_home: home } : m)) });
}
</script>

<template>
  <div class="pc-page">
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <template v-if="team">
      <div class="team-members__edit">
        <div class="pc-field">
          <span class="pc-field-label">{{ t("org.lead") }}</span>
          <EmployeePicker
            v-if="authStore.canEdit"
            :model-value="team.lead"
            :label="t('org.lead')"
            :disabled="saving"
            @update:model-value="save({ lead_id: $event?.id ?? null })"
          />
          <p v-else class="team-members__lead">{{ team.lead?.name ?? t("org.noLead") }}</p>
          <span class="pc-hint">{{ t("org.leadHint") }}</span>
        </div>
        <div v-if="authStore.canEdit" class="pc-field">
          <span class="pc-field-label">{{ t("org.addMember") }}</span>
          <EmployeePicker
            :label="t('org.addMember')"
            :exclude-ids="team.members.map((e) => e.id)"
            :disabled="saving"
            @update:model-value="add"
          />
          <span class="pc-hint">
            {{ t("org.addMemberHint") }}
            <RouterLink :to="{ path: '/organization', query: { tab: 'employees' } }">{{ t("org.tabEmployees") }}</RouterLink>
          </span>
        </div>
      </div>
      <HTable :is-empty="members.length === 0">
        <template #head>
          <tr>
            <th>{{ t("org.name") }}</th>
            <th>{{ t("org.role") }}</th>
            <th>{{ t("org.location") }}</th>
            <th>{{ t("org.tags") }}</th>
            <th>{{ t("org.homeTeam") }}</th>
            <th v-if="authStore.canEdit"><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
          </tr>
        </template>
        <tr v-for="e in members" :key="e.id">
          <td>
            <RouterLink :to="{ path: '/organization', query: { tab: 'employees', person: e.id } }" class="pc-name-link">{{ e.name }}</RouterLink>
          </td>
          <td>{{ e.role?.name ?? "—" }}</td>
          <td>{{ e.location?.name ?? "—" }}</td>
          <td>
            <div class="team-members__tags"><HTag v-for="tag in e.tags" :key="tag.id" :label="tag.name" /></div>
          </td>
          <td>
            <input
              v-if="authStore.canEdit"
              type="checkbox"
              :checked="isHome(e)"
              :disabled="saving || e.teams.length < 2"
              :aria-label="t('org.isHomeTeam', { name: e.name })"
              @change="setHome(e.id, ($event.target as HTMLInputElement).checked)"
            />
            <template v-else>{{ isHome(e) ? "✓" : "—" }}</template>
          </td>
          <td v-if="authStore.canEdit" class="pc-row-actions">
            <HIconButton :icon="iconTrash" :label="t('org.removeMember', { name: e.name })" tone="danger" :disabled="saving" @click="remove(e.id)" />
          </td>
        </tr>
        <template #empty>
          <p class="pc-empty pc-empty__text">{{ t("org.emptyMembers") }}</p>
        </template>
      </HTable>
    </template>
  </div>
</template>

<style scoped lang="scss">
.team-members {
  &__edit {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
    gap: 1rem;
    max-width: 760px;
  }

  &__lead {
    margin: 0;
    font-weight: 500;
  }

  &__tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
}
</style>
