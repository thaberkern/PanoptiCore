<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { HButton, HInput } from "@/components/ui";
import { type EmployeeDTO, orgApi, type RefDTO } from "@/api/organization";
import { vModalEscape } from "@/composables/vModalEscape";
import { orgError } from "@/organization/errors";
import type { OrgLists } from "@/organization/useOrgLists";
import { useAuthStore } from "@/stores/auth";
import EmployeePicker from "./EmployeePicker.vue";
import MultiSelect from "./MultiSelect.vue";

const props = defineProps<{ employee: EmployeeDTO | null; lists: OrgLists }>();
const emit = defineEmits<{ close: []; saved: [employee: EmployeeDTO] }>();

const { t } = useI18n();
const authStore = useAuthStore();

const source = props.employee;
const name = ref(source?.name ?? "");
const email = ref(source?.email ?? "");
const externalId = ref(source?.external_id ?? "");
const locationId = ref(source?.location?.id ?? "");
const roleId = ref(source?.role?.id ?? "");
const tagIds = ref(source?.tags.map((x) => x.id) ?? []);
const teamIds = ref(source?.teams.map((x) => x.id) ?? []);
const homeTeam = ref(source?.teams.find((x) => x.is_home)?.id ?? "");
const manager = ref<RefDTO | null>(
  source?.manager_id && source.supervisor ? { id: source.supervisor.id, name: source.supervisor.name } : null,
);
const saving = ref(false);
const error = ref("");

const toOptions = (items: RefDTO[]) => items.map((x) => ({ value: x.id, label: x.name }));
const chosenTeams = computed(() =>
  teamIds.value.flatMap((id) => props.lists.teams.find((team) => team.id === id) ?? []),
);
/** The first team is the home team until another one is chosen. */
const homeTeamId = computed({
  get: () => (teamIds.value.includes(homeTeam.value) ? homeTeam.value : (teamIds.value[0] ?? "")),
  set: (id: string) => (homeTeam.value = id),
});
const supervisorHint = computed(() => {
  if (manager.value) return t("org.managerSet");
  const team = props.lists.teams.find((x) => x.id === homeTeamId.value);
  if (team?.lead && team.lead.id !== source?.id) return t("org.managerFromTeam", { name: team.lead.name, team: team.name });
  return t("org.managerNone");
});

async function save() {
  const token = authStore.accessToken;
  if (!token || saving.value) return;
  saving.value = true;
  error.value = "";
  const payload = {
    name: name.value.trim(),
    email: email.value.trim(),
    external_id: externalId.value.trim() || null,
    location_id: locationId.value || null,
    role_id: roleId.value || null,
    manager_id: manager.value?.id ?? null,
    tag_ids: tagIds.value,
    team_ids: teamIds.value,
    home_team_id: homeTeamId.value || null,
  };
  try {
    emit(
      "saved",
      source
        ? await orgApi.updateEmployee(token, source.id, source.version, payload)
        : await orgApi.createEmployee(token, payload),
    );
  } catch (err) {
    error.value = orgError(err);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('close')">
    <form
      v-modal-escape="() => emit('close')"
      class="pc-modal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="employee-form-title"
      @submit.prevent="save"
    >
      <div class="pc-modal__head">
        <h2 id="employee-form-title" class="pc-modal__title">{{ employee ? t("org.editEmployee") : t("org.newEmployee") }}</h2>
      </div>
      <div class="pc-field-row">
        <HInput v-model="name" :label="t('org.name')" maxlength="200" required />
        <HInput v-model="email" :label="t('org.email')" type="email" required />
      </div>
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("org.location") }}</span>
          <select v-model="locationId">
            <option value="">{{ t("org.notSet") }}</option>
            <option v-for="l in lists.locations" :key="l.id" :value="l.id">{{ l.name }}</option>
          </select>
        </label>
        <label class="pc-field">
          <span>{{ t("org.role") }}</span>
          <select v-model="roleId">
            <option value="">{{ t("org.notSet") }}</option>
            <option v-for="r in lists.roles" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
        </label>
      </div>
      <div class="pc-field">
        <span class="pc-field-label">{{ t("org.tags") }}</span>
        <MultiSelect v-model="tagIds" :options="toOptions(lists.tags)" :label="t('org.tags')" :placeholder="t('org.notSet')" />
      </div>
      <div class="pc-field-row">
        <div class="pc-field">
          <span class="pc-field-label">{{ t("org.teams") }}</span>
          <MultiSelect v-model="teamIds" :options="toOptions(lists.teams)" :label="t('org.teams')" :placeholder="t('org.notSet')" />
        </div>
        <label class="pc-field">
          <span>{{ t("org.homeTeam") }}</span>
          <select v-model="homeTeamId" :disabled="chosenTeams.length < 2">
            <option v-if="chosenTeams.length === 0" value="">{{ t("org.notSet") }}</option>
            <option v-for="team in chosenTeams" :key="team.id" :value="team.id">{{ team.name }}</option>
          </select>
        </label>
      </div>
      <div class="pc-field">
        <span class="pc-field-label">{{ t("org.supervisor") }}</span>
        <EmployeePicker v-model="manager" :label="t('org.supervisor')" :exclude-ids="employee ? [employee.id] : []" />
        <span class="pc-hint">{{ supervisorHint }}</span>
      </div>
      <HInput v-model="externalId" :label="t('org.externalId')" :hint="t('org.externalIdHint')" maxlength="200" />
      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('close')" />
        <HButton :label="t('common.save')" type="submit" :loading="saving" />
      </div>
    </form>
  </div>
</template>
