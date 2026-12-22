<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import { iconEdit, iconKey, iconUserOff, iconUserOn } from "@/assets/icons";
import { HButton, HIconButton, HInput, HTable, HTag } from "@/components/ui";
import { ApiError, apiClient, type ManagedUserDTO, type OneTimePasswordDTO, type UserStatus } from "@/api/client";
import { confirmDialog } from "@/composables/useConfirm";
import { vModalEscape } from "@/composables/vModalEscape";
import { USER_ROLES, useAuthStore, type UserRole } from "@/stores/auth";
import { encodeFilter } from "@/utils/filterUrl";
import { formatDate } from "@/utils/format";

const PAGE_SIZE = 50;
const STATUSES: UserStatus[] = ["active", "password_pending", "inactive"];
const STATUS_COLORS = { active: "success", password_pending: "warning", inactive: "neutral" } as const;
const KNOWN_ERRORS = ["EMAIL_TAKEN", "LAST_ADMIN", "SELF_CHANGE_FORBIDDEN"];

const { t, locale } = useI18n();
const authStore = useAuthStore();

const users = ref<ManagedUserDTO[]>([]);
const total = ref(0);
const query = ref("");
const roleFilter = ref<UserRole | "">("");
const statusFilter = ref<UserStatus | "">("");
const loading = ref(false);
const statusMessage = ref("");
const errorMessage = ref("");

const dialog = ref<"" | "form" | "reset" | "password">("");
const selected = ref<ManagedUserDTO | null>(null);
const saving = ref(false);
const formError = ref("");
const name = ref("");
const email = ref("");
const role = ref<UserRole>("Viewer");
const revokeTokens = ref(false);
const issued = ref<(OneTimePasswordDTO & { email: string }) | null>(null);
const copied = ref(false);

const editsSelf = computed(() => selected.value !== null && isSelf(selected.value));

function isSelf(user: ManagedUserDTO): boolean {
  return user.id === authStore.principal?.userId;
}

function describeError(err: unknown): string {
  if (err instanceof ApiError && KNOWN_ERRORS.includes(err.code)) return t(`users.errors.${err.code}`);
  if (err instanceof ApiError && err.status === 400) return t("users.errors.invalid");
  return t("users.errors.failed");
}

let requestId = 0;
async function load(append = false) {
  if (!authStore.accessToken) return;
  const id = ++requestId;
  loading.value = true;
  try {
    const page = await apiClient.listManagedUsers(authStore.accessToken, {
      q: query.value,
      role: roleFilter.value,
      status: statusFilter.value,
      limit: PAGE_SIZE,
      offset: append ? users.value.length : 0,
    });
    if (id !== requestId) return;
    users.value = append ? [...users.value, ...page.items] : page.items;
    total.value = page.total;
  } catch (err) {
    if (id === requestId) errorMessage.value = describeError(err);
  } finally {
    if (id === requestId) loading.value = false;
  }
}

let debounce: ReturnType<typeof setTimeout> | undefined;
watch(query, () => {
  clearTimeout(debounce);
  debounce = setTimeout(() => void load(), 250);
});
watch([roleFilter, statusFilter], () => void load());
onMounted(load);
onBeforeUnmount(() => clearTimeout(debounce));

function open(kind: "form" | "reset", user: ManagedUserDTO | null) {
  selected.value = user;
  formError.value = "";
  statusMessage.value = "";
  errorMessage.value = "";
  name.value = user?.display_name ?? "";
  email.value = user?.email ?? "";
  role.value = user?.role ?? "Viewer";
  revokeTokens.value = false;
  dialog.value = kind;
}

function closeDialog() {
  dialog.value = "";
  issued.value = null;
}

function showPassword(result: OneTimePasswordDTO, address: string) {
  issued.value = { ...result, email: address };
  copied.value = false;
  dialog.value = "password";
}

async function submit(action: (token: string) => Promise<void>) {
  if (!authStore.accessToken || saving.value) return;
  saving.value = true;
  formError.value = "";
  try {
    await action(authStore.accessToken);
    await load();
  } catch (err) {
    formError.value = describeError(err);
  } finally {
    saving.value = false;
  }
}

function saveForm() {
  const payload = { display_name: name.value.trim(), role: role.value };
  const user = selected.value;
  return submit(async (token) => {
    if (user) {
      await apiClient.updateUser(token, user.id, payload);
      closeDialog();
      statusMessage.value = t("users.saved", { name: payload.display_name });
      if (isSelf(user)) await authStore.syncPrincipal();
    } else {
      showPassword(await apiClient.createUser(token, { ...payload, email: email.value.trim() }), email.value.trim());
    }
  });
}

function resetPassword() {
  const user = selected.value;
  if (!user) return;
  return submit(async (token) => {
    showPassword(await apiClient.resetUserPassword(token, user.id, revokeTokens.value), user.email);
  });
}

async function setActive(user: ManagedUserDTO, active: boolean) {
  const ok = await confirmDialog({
    title: t(active ? "users.reactivateTitle" : "users.deactivateTitle", { name: user.display_name }),
    message: t(active ? "users.reactivateText" : "users.deactivateText"),
    link:
      !active && user.owned_components
        ? { to: ownedLink(user), label: t("users.ownsText", { count: user.owned_components }, user.owned_components) }
        : undefined,
    confirmLabel: t(active ? "users.reactivate" : "users.deactivate"),
    danger: !active,
  });
  if (!ok || !authStore.accessToken) return;
  statusMessage.value = "";
  errorMessage.value = "";
  try {
    if (active) {
      showPassword(await apiClient.reactivateUser(authStore.accessToken, user.id), user.email);
    } else {
      await apiClient.deactivateUser(authStore.accessToken, user.id);
      statusMessage.value = t("users.deactivated", { name: user.display_name });
    }
    await load();
  } catch (err) {
    errorMessage.value = describeError(err);
  }
}

async function copyPassword() {
  if (!issued.value) return;
  try {
    await navigator.clipboard.writeText(issued.value.one_time_password);
    copied.value = true;
  } catch {
    // Without clipboard access the password can still be selected.
  }
}

function ownedLink(user: ManagedUserDTO) {
  const filter = encodeFilter({
    combinator: "AND",
    rules: [{ field: "owner_user_id", operator: "eq", value: user.id }],
  });
  return { path: "/inventory", query: { filter } };
}

</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <div class="pc-search">
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="11" cy="11" r="8" />
          <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
        </svg>
        <input v-model="query" type="search" :placeholder="t('users.search')" :aria-label="t('users.search')" />
      </div>
      <select v-model="roleFilter" :aria-label="t('users.role')">
        <option value="">{{ t("users.allRoles") }}</option>
        <option v-for="r in USER_ROLES" :key="r" :value="r">{{ t(`userRoles.${r}`) }}</option>
      </select>
      <select v-model="statusFilter" :aria-label="t('users.status')">
        <option value="">{{ t("users.allStatuses") }}</option>
        <option v-for="s in STATUSES" :key="s" :value="s">{{ t(`users.statuses.${s}`) }}</option>
      </select>
      <HButton class="users__new" :label="t('users.new')" @click="open('form', null)" />
    </div>

    <p v-if="statusMessage" class="pc-alert pc-alert--ok" role="status">{{ statusMessage }}</p>
    <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>

    <HTable :is-empty="users.length === 0 && !loading">
      <template #head>
        <tr>
          <th>{{ t("users.name") }}</th>
          <th>{{ t("users.role") }}</th>
          <th>{{ t("users.status") }}</th>
          <th>{{ t("users.lastLogin") }}</th>
          <th>{{ t("users.owned") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="u in users" :key="u.id">
        <td>
          <div class="users__name">{{ u.display_name }} <span v-if="isSelf(u)" class="pc-muted">({{ t("users.you") }})</span></div>
          <div class="pc-muted users__email">{{ u.email }}</div>
        </td>
        <td>{{ t(`userRoles.${u.role}`) }}</td>
        <td><HTag :label="t(`users.statuses.${u.status}`)" :color="STATUS_COLORS[u.status]" /></td>
        <td class="pc-muted">{{ u.last_login_at ? formatDate(u.last_login_at, locale) : "—" }}</td>
        <td>
          <RouterLink v-if="u.owned_components" :to="ownedLink(u)" class="pc-name-link">{{ u.owned_components }}</RouterLink>
          <span v-else class="pc-muted">—</span>
        </td>
        <td class="pc-row-actions">
          <template v-if="u.status !== 'inactive'">
            <HIconButton :icon="iconEdit" :label="t('common.edit')" @click="open('form', u)" />
            <template v-if="!isSelf(u)">
              <HIconButton :icon="iconKey" :label="t('users.reset')" @click="open('reset', u)" />
              <HIconButton :icon="iconUserOff" :label="t('users.deactivate')" tone="danger" @click="setActive(u, false)" />
            </template>
          </template>
          <HIconButton v-else :icon="iconUserOn" :label="t('users.reactivate')" @click="setActive(u, true)" />
        </td>
      </tr>
      <template #empty>
        <p class="pc-empty pc-empty__text">{{ t("users.empty") }}</p>
      </template>
    </HTable>
    <div v-if="users.length < total">
      <HButton
        :label="t('inventory.loadMoreChildren', { loaded: users.length, total })"
        variant="secondary"
        size="sm"
        :loading="loading"
        @click="load(true)"
      />
    </div>

    <div v-if="dialog === 'form'" class="pc-modal-backdrop" @click.self="closeDialog">
      <form v-modal-escape="closeDialog" class="pc-modal" role="dialog" aria-modal="true" aria-labelledby="users-form-title" @submit.prevent="saveForm">
        <div class="pc-modal__head">
          <h2 id="users-form-title" class="pc-modal__title">{{ selected ? t("users.editTitle") : t("users.new") }}</h2>
        </div>
        <HInput v-model="name" :label="t('users.name')" maxlength="200" required />
        <HInput
          v-model="email"
          :label="t('login.email')"
          type="email"
          :disabled="selected !== null"
          :hint="selected ? t('users.emailFixed') : undefined"
          required
        />
        <label class="pc-field">
          <span>{{ t("users.role") }}</span>
          <select v-model="role" :disabled="editsSelf">
            <option v-for="r in USER_ROLES" :key="r" :value="r">{{ t(`userRoles.${r}`) }}</option>
          </select>
          <span class="pc-hint">{{ editsSelf ? t("users.ownRole") : t(`users.roleHints.${role}`) }}</span>
        </label>
        <p v-if="formError" class="pc-alert pc-alert--err" role="alert">{{ formError }}</p>
        <div class="pc-form-actions">
          <HButton :label="t('common.cancel')" variant="secondary" @click="closeDialog" />
          <HButton :label="selected ? t('common.save') : t('users.create')" type="submit" :loading="saving" />
        </div>
      </form>
    </div>

    <div v-else-if="dialog === 'reset' && selected" class="pc-modal-backdrop" @click.self="closeDialog">
      <form v-modal-escape="closeDialog" class="pc-modal" role="dialog" aria-modal="true" aria-labelledby="users-reset-title" @submit.prevent="resetPassword">
        <div class="pc-modal__head">
          <h2 id="users-reset-title" class="pc-modal__title">{{ t("users.resetTitle", { name: selected.display_name }) }}</h2>
        </div>
        <p class="users__text">{{ t("users.resetText") }}</p>
        <label class="pc-check">
          <input v-model="revokeTokens" type="checkbox" />
          <span>{{ t("users.revokeTokens") }}</span>
        </label>
        <p v-if="formError" class="pc-alert pc-alert--err" role="alert">{{ formError }}</p>
        <div class="pc-form-actions">
          <HButton :label="t('common.cancel')" variant="secondary" @click="closeDialog" />
          <HButton :label="t('users.reset')" type="submit" :loading="saving" />
        </div>
      </form>
    </div>

    <!-- No closing by backdrop or Escape: the password cannot be shown again. -->
    <div v-else-if="dialog === 'password' && issued" class="pc-modal-backdrop">
      <div class="pc-modal" role="dialog" aria-modal="true" aria-labelledby="users-password-title">
        <div class="pc-modal__head">
          <h2 id="users-password-title" class="pc-modal__title">{{ t("users.passwordTitle") }}</h2>
        </div>
        <p class="users__text">{{ t("users.passwordText", { email: issued.email, date: formatDate(issued.expires_at, locale) }) }}</p>
        <div class="users__password">
          <code>{{ issued.one_time_password }}</code>
          <HButton :label="copied ? t('users.copied') : t('users.copy')" variant="secondary" @click="copyPassword" />
        </div>
        <p class="pc-alert pc-alert--warn">{{ t("users.passwordOnce") }}</p>
        <div class="pc-form-actions">
          <HButton :label="t('users.done')" @click="closeDialog" />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.users {
  &__new {
    margin-left: auto;
  }

  &__name {
    font-weight: 500;
  }

  &__email {
    font-size: 0.78rem;
  }

  &__text {
    margin: 0;
    font-size: 0.875rem;
    line-height: 1.5;
  }

  &__password {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;

    code {
      flex: 1;
      padding: 0.55rem 0.75rem;
      border: 1px solid var(--border-strong);
      border-radius: var(--pc-radius);
      background: var(--surface-2);
      font-family: var(--font-mono);
      font-size: 0.95rem;
      white-space: nowrap;
      user-select: all;
    }
  }
}
</style>
