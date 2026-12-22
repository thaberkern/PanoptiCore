<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { HButton, HTag } from "@/components/ui";
import { type EmployeeDetailDTO, orgApi } from "@/api/organization";
import { confirmDialog, confirmState } from "@/composables/useConfirm";
import { locationLabel } from "@/organization/countries";
import { orgError } from "@/organization/errors";
import { useAuthStore } from "@/stores/auth";

/** Side panel with everything about one person. `revision` triggers a reload after changes. */
const props = defineProps<{ employeeId: string; revision: number; paused: boolean }>();
const emit = defineEmits<{
  close: [];
  open: [employeeId: string];
  edit: [employee: EmployeeDetailDTO];
  deleted: [name: string];
}>();

const { t, locale } = useI18n();
const authStore = useAuthStore();
const employee = ref<EmployeeDetailDTO | null>(null);
const error = ref("");

watch(
  () => [props.employeeId, props.revision],
  async () => {
    const id = props.employeeId;
    error.value = "";
    if (employee.value?.id !== id) employee.value = null;
    if (!authStore.accessToken) return;
    try {
      const loaded = await orgApi.getEmployee(authStore.accessToken, id);
      if (id === props.employeeId) employee.value = loaded;
    } catch (err) {
      if (id === props.employeeId) error.value = orgError(err);
    }
  },
  { immediate: true },
);

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape" && !props.paused && !confirmState.open) emit("close");
}
onMounted(() => window.addEventListener("keydown", onKeydown));
onBeforeUnmount(() => window.removeEventListener("keydown", onKeydown));

async function remove() {
  const target = employee.value;
  if (!target) return;
  const parts = [t("org.deleteText")];
  if (target.reports.length > 0) parts.push(t("org.deleteReports", { count: target.reports.length }, target.reports.length));
  if (target.leads.length > 0) parts.push(t("org.deleteLeads", { teams: target.leads.map((x) => x.name).join(", ") }));
  const ok = await confirmDialog({
    title: t("common.confirmDeleteTitle", { name: target.name }),
    message: parts.join(" "),
    confirmLabel: t("common.delete"),
    danger: true,
  });
  if (!ok || !authStore.accessToken) return;
  try {
    await orgApi.deleteEmployee(authStore.accessToken, target.id);
    emit("deleted", target.name);
  } catch (err) {
    error.value = orgError(err);
  }
}
</script>

<template>
  <aside class="employee-panel" :aria-label="employee?.name ?? t('org.details')">
    <div class="employee-panel__head">
      <div>
        <h2>{{ employee?.name ?? t("common.loading") }}</h2>
        <p v-if="employee?.role" class="pc-muted">{{ employee.role.name }}</p>
      </div>
      <button type="button" class="pc-icon-btn pc-icon-btn--ghost" :title="t('common.close')" :aria-label="t('common.close')" @click="emit('close')">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
      </button>
    </div>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <dl v-if="employee" class="employee-panel__facts">
      <div>
        <dt>{{ t("org.email") }}</dt>
        <dd><a :href="`mailto:${employee.email}`">{{ employee.email }}</a></dd>
      </div>
      <div v-if="employee.location">
        <dt>{{ t("org.location") }}</dt>
        <dd>{{ locationLabel(employee.location, locale) }}</dd>
      </div>
      <div v-if="employee.tags.length > 0">
        <dt>{{ t("org.tags") }}</dt>
        <dd class="employee-panel__tags"><HTag v-for="tag in employee.tags" :key="tag.id" :label="tag.name" /></dd>
      </div>
      <div>
        <dt>{{ t("org.supervisor") }}</dt>
        <dd v-if="employee.supervisor">
          <button type="button" class="employee-panel__link" @click="emit('open', employee.supervisor.id)">{{ employee.supervisor.name }}</button>
          <span class="pc-muted"> ({{ t(`org.source.${employee.supervisor.source}`) }})</span>
        </dd>
        <dd v-else class="pc-muted">{{ t("org.none") }}</dd>
      </div>
      <div v-if="employee.reports.length > 0">
        <dt>{{ t("org.reports", { count: employee.reports.length }) }}</dt>
        <dd>
          <ul>
            <li v-for="r in employee.reports" :key="r.id">
              <button type="button" class="employee-panel__link" @click="emit('open', r.id)">{{ r.name }}</button>
            </li>
          </ul>
        </dd>
      </div>
      <div v-if="employee.teams.length > 0">
        <dt>{{ t("org.teams") }}</dt>
        <dd>
          <ul>
            <li v-for="team in employee.teams" :key="team.id">
              <RouterLink :to="{ path: `/inventory/${team.id}`, query: { tab: 'members' } }" class="pc-name-link">{{ team.name }}</RouterLink>
              <span v-if="team.is_home" class="pc-muted"> ({{ t("org.homeTeam") }})</span>
            </li>
          </ul>
        </dd>
      </div>
      <div v-if="employee.leads.length > 0">
        <dt>{{ t("org.leads") }}</dt>
        <dd>{{ employee.leads.map((x) => x.name).join(", ") }}</dd>
      </div>
      <div v-if="employee.user">
        <dt>{{ t("org.account") }}</dt>
        <dd>
          {{ employee.user.display_name }}
          <span v-if="employee.user.inactive" class="pc-muted">({{ t("users.statuses.inactive") }})</span>
        </dd>
      </div>
      <div v-if="employee.owned_components.length > 0">
        <dt>{{ t("org.owned") }}</dt>
        <dd>
          <ul>
            <li v-for="c in employee.owned_components" :key="c.id">
              <RouterLink :to="`/inventory/${c.id}`" class="pc-name-link">{{ c.name }}</RouterLink>
              <span class="pc-muted"> {{ c.type }}</span>
            </li>
          </ul>
        </dd>
      </div>
    </dl>
    <div v-if="employee && authStore.canEdit" class="employee-panel__actions">
      <HButton v-if="authStore.canDelete" :label="t('common.delete')" variant="danger" size="sm" @click="remove" />
      <HButton :label="t('common.edit')" size="sm" @click="emit('edit', employee)" />
    </div>
  </aside>
</template>

<style scoped lang="scss">
.employee-panel {
  position: fixed;
  z-index: 40;
  top: 0;
  right: 0;
  bottom: 0;
  display: flex;
  flex-direction: column;
  gap: 1rem;
  width: min(360px, 100vw);
  padding: 1.2rem 1.3rem;
  overflow-y: auto;
  border-left: 1px solid var(--border);
  background: var(--surface);
  box-shadow: var(--pop-shadow);

  &__head {
    display: flex;
    justify-content: space-between;
    gap: 0.75rem;

    h2 {
      margin: 0;
      font-size: 1.15rem;
    }

    p {
      margin: 0.15rem 0 0;
      font-size: 0.875rem;
    }
  }

  &__facts {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    margin: 0;
    font-size: 0.875rem;

    dt {
      margin-bottom: 0.15rem;
      color: var(--muted);
      font-size: 0.78rem;
      font-weight: 500;
    }

    dd {
      margin: 0;
      overflow-wrap: anywhere;
    }

    ul {
      display: flex;
      flex-direction: column;
      gap: 0.2rem;
      margin: 0;
      padding: 0;
      list-style: none;
    }

    a {
      color: var(--accent-text);
    }
  }

  &__tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem;
  }

  &__link {
    padding: 0;
    border: none;
    background: none;
    color: var(--accent-text);
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:hover {
      text-decoration: underline;
    }

    &:focus-visible {
      outline: none;
      border-radius: 4px;
      box-shadow: var(--focus-ring);
    }
  }

  &__actions {
    display: flex;
    justify-content: flex-end;
    gap: 0.6rem;
    margin-top: auto;
    padding-top: 0.75rem;
    border-top: 1px solid var(--border);
  }
}
</style>
