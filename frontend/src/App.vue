<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, RouterView, useRoute, useRouter } from "vue-router";
import { type NotificationsDTO, tasksApi } from "@/api/tasks";
import {
  iconAdminDuotone,
  iconArmDiagramDuotone,
  iconCapabilityMapDuotone,
  iconDashboardDuotone,
  iconInventoryDuotone,
  iconOrganizationDuotone,
  iconRoadmapDuotone,
  iconTasksDuotone,
  iconTechnologyDuotone,
} from "@/assets/duotoneIcons";
import ConfirmDialog from "@/components/ConfirmDialog.vue";
import { useAuthStore } from "@/stores/auth";
import { usePreferencesStore } from "@/stores/preferences";
import { useTasksStore } from "@/stores/tasks";

const { t } = useI18n();
const authStore = useAuthStore();
const preferences = usePreferencesStore();
const tasksStore = useTasksStore();
const route = useRoute();
const router = useRouter();

const mobileMenuOpen = ref(false);
const profileMenuOpen = ref(false);
const globalSearch = ref("");
const appVersion = typeof __APP_VERSION__ !== "undefined" ? __APP_VERSION__ : "dev";

/** Pages without navigation. */
const isBareRoute = computed(() => route.name === "login" || route.name === "password");

const userDisplayName = computed(
  () => authStore.principal?.displayName ?? t("nav.guestUser"),
);

const userInitials = computed(() => {
  const name = userDisplayName.value.trim();
  if (!name) return "PC";
  const parts = name.split(/\s+/);
  if (parts.length >= 2) {
    return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
  }
  return name.slice(0, 2).toUpperCase();
});

const roleLabel = computed(() => (authStore.role ? t(`userRoles.${authStore.role}`) : ""));

const themeLabel = computed(() => {
  if (preferences.colorScheme === "dark") return t("nav.themeDark");
  if (preferences.colorScheme === "light") return t("nav.themeLight");
  return t("nav.themeAuto");
});

function cycleTheme() {
  if (preferences.colorScheme === "light") {
    preferences.colorScheme = "dark";
  } else if (preferences.colorScheme === "dark") {
    preferences.colorScheme = "auto";
  } else {
    preferences.colorScheme = "light";
  }
}

function toggleLocale() {
  preferences.locale = preferences.locale === "de-DE" ? "en-US" : "de-DE";
}

/** Email settings of the signed-in user. Emails use the language of the UI. */
const notifications = ref<NotificationsDTO | null>(null);

async function saveNotifications(change: { digest_enabled?: boolean; locale?: string }) {
  if (!authStore.accessToken) return;
  try {
    notifications.value = await tasksApi.saveNotifications(authStore.accessToken, change);
  } catch {
    // The menu keeps showing the stored value.
  }
}
async function loadAccount() {
  notifications.value = null;
  if (!authStore.accessToken || isBareRoute.value) return;
  void tasksStore.refresh();
  try {
    notifications.value = await tasksApi.notifications(authStore.accessToken);
  } catch {
    return;
  }
  if (notifications.value.locale !== preferences.locale) await saveNotifications({ locale: preferences.locale });
}
watch([() => authStore.principal?.userId, isBareRoute], loadAccount, { immediate: true });
watch(() => preferences.locale, (locale) => saveNotifications({ locale }));

function submitGlobalSearch() {
  const q = globalSearch.value.trim();
  router.push({ path: "/inventory", query: q ? { q } : undefined });
}

function closeMenusOnOutsideClick(ev: MouseEvent) {
  const target = ev.target as HTMLElement | null;
  if (!target?.closest(".mokka-top-actions")) {
    profileMenuOpen.value = false;
  }
}

async function handleLogout() {
  profileMenuOpen.value = false;
  mobileMenuOpen.value = false;
  authStore.clearSession();
  await router.push("/login");
}

onMounted(() => {
  document.addEventListener("click", closeMenusOnOutsideClick);
});

onBeforeUnmount(() => {
  document.removeEventListener("click", closeMenusOnOutsideClick);
});
</script>

<template>
  <RouterView v-if="isBareRoute" />

  <div v-else class="mokka-app">
    <aside class="mokka-side" :class="{ open: mobileMenuOpen }">
      <div class="mokka-side-head">
        <RouterLink to="/" class="mokka-brand" @click="mobileMenuOpen = false">
          <img src="/favicon.svg" alt="PanoptiCore" />
          <span><b>Panopti</b><span class="wave">Core</span></span>
        </RouterLink>

        <button
          type="button"
          class="mokka-side-toggle"
          :aria-label="t('nav.toggleNav')"
          @click="mobileMenuOpen = !mobileMenuOpen"
        >
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M4 6h16M4 12h16M4 18h16" stroke-linecap="round" />
          </svg>
        </button>
      </div>

      <div class="mokka-side-body">
        <div class="mokka-nav-label">{{ t("nav.workspace") }}</div>
        <nav class="mokka-nav-list" :aria-label="t('nav.workspace')">
          <RouterLink
            to="/"
            class="mokka-nav-item"
            :class="{ active: route.path === '/' }"
            @click="mobileMenuOpen = false"
          >
            <span class="mokka-nav-icon" v-html="iconDashboardDuotone" />
            <span>{{ t("nav.dashboard") }}</span>
          </RouterLink>

          <RouterLink
            to="/tasks"
            class="mokka-nav-item"
            :class="{ active: route.path.startsWith('/tasks') || route.path.startsWith('/surveys') }"
            @click="mobileMenuOpen = false"
          >
            <span class="mokka-nav-icon" v-html="iconTasksDuotone" />
            <span>{{ t("tasks.title") }}</span>
            <span
              v-if="tasksStore.openCount > 0"
              class="nav-count"
              :aria-label="t('tasks.openCount', { count: tasksStore.openCount }, tasksStore.openCount)"
            >
              {{ tasksStore.openCount }}
            </span>
          </RouterLink>

          <RouterLink
            to="/inventory"
            class="mokka-nav-item"
            :class="{ active: route.path.startsWith('/inventory') || route.path.startsWith('/components') }"
            @click="mobileMenuOpen = false"
          >
            <span class="mokka-nav-icon" v-html="iconInventoryDuotone" />
            <span>{{ t("nav.inventory") }}</span>
          </RouterLink>

          <RouterLink
            to="/arm-diagrams"
            class="mokka-nav-item"
            :class="{ active: route.path.startsWith('/arm-diagrams') }"
            @click="mobileMenuOpen = false"
          >
            <span class="mokka-nav-icon" v-html="iconArmDiagramDuotone" />
            <span>{{ t("nav.armDiagrams") }}</span>
          </RouterLink>

          <RouterLink
            to="/capabilities"
            class="mokka-nav-item"
            :class="{ active: route.path.startsWith('/capabilities') }"
            @click="mobileMenuOpen = false"
          >
            <span class="mokka-nav-icon" v-html="iconCapabilityMapDuotone" />
            <span>{{ t("nav.capabilities") }}</span>
          </RouterLink>

          <RouterLink
            to="/roadmap"
            class="mokka-nav-item"
            :class="{ active: route.path.startsWith('/roadmap') || route.path.startsWith('/scenarios') }"
            @click="mobileMenuOpen = false"
          >
            <span class="mokka-nav-icon" v-html="iconRoadmapDuotone" />
            <span>{{ t("roadmap.title") }}</span>
          </RouterLink>

          <RouterLink
            to="/technologies"
            class="mokka-nav-item"
            :class="{ active: route.path.startsWith('/technologies') }"
            @click="mobileMenuOpen = false"
          >
            <span class="mokka-nav-icon" v-html="iconTechnologyDuotone" />
            <span>{{ t("tech.title") }}</span>
          </RouterLink>

          <RouterLink
            to="/organization"
            class="mokka-nav-item"
            :class="{ active: route.path.startsWith('/organization') }"
            @click="mobileMenuOpen = false"
          >
            <span class="mokka-nav-icon" v-html="iconOrganizationDuotone" />
            <span>{{ t("nav.organization") }}</span>
          </RouterLink>

          <RouterLink
            to="/adrs"
            class="mokka-nav-item"
            :class="{ active: route.path.startsWith('/adrs') }"
            @click="mobileMenuOpen = false"
          >
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8">
              <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" stroke-linejoin="round" />
              <polyline points="14 2 14 8 20 8" stroke-linejoin="round" />
              <line x1="8" y1="13" x2="16" y2="13" stroke-linecap="round" />
              <line x1="8" y1="17" x2="13" y2="17" stroke-linecap="round" />
            </svg>
            <span>{{ t("nav.adrs") }}</span>
          </RouterLink>
        </nav>

        <template v-if="authStore.canManageKpis">
          <hr class="mokka-nav-sep" />
          <div class="mokka-nav-label">{{ t("nav.governance") }}</div>
          <nav class="mokka-nav-list" :aria-label="t('nav.governance')">
            <RouterLink
              to="/admin"
              class="mokka-nav-item"
              :class="{ active: route.path.startsWith('/admin') }"
              @click="mobileMenuOpen = false"
            >
              <span class="mokka-nav-icon" v-html="iconAdminDuotone" />
              <span>{{ t("nav.admin") }}</span>
            </RouterLink>
          </nav>
        </template>

        <div class="mokka-side-foot">
          <hr class="mokka-nav-sep" />
          <div class="mokka-side-controls">
            <button type="button" class="mokka-side-chip" :title="t('nav.theme')" @click="cycleTheme">
              {{ t("nav.theme") }}: {{ themeLabel }}
            </button>
            <button type="button" class="mokka-side-chip" :title="t('nav.language')" @click="toggleLocale">
              {{ preferences.locale === "de-DE" ? "DE" : "EN" }}
            </button>
          </div>

          <button
            v-if="authStore.isAuthenticated"
            type="button"
            class="mokka-nav-item"
            @click="handleLogout"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" stroke-linecap="round" />
              <polyline points="16 17 21 12 16 7" stroke-linecap="round" stroke-linejoin="round" />
              <line x1="21" y1="12" x2="9" y2="12" stroke-linecap="round" />
            </svg>
            <span>{{ t("nav.signOut") }}</span>
          </button>

          <RouterLink v-else to="/login" class="mokka-nav-item" @click="mobileMenuOpen = false">
            <span>{{ t("nav.signIn") }}</span>
          </RouterLink>

          <div class="mokka-sidebar-footer">PanoptiCore v{{ appVersion }}</div>
        </div>
      </div>
    </aside>

    <div class="mokka-content">
      <header class="mokka-top-bar">
        <form class="mokka-search-pill" @submit.prevent="submitGlobalSearch">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8" />
            <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
          </svg>
          <input
            v-model="globalSearch"
            type="search"
            :placeholder="t('inventory.searchPlaceholder')"
            :aria-label="t('nav.searchLabel')"
          />
          <button type="submit" class="mokka-search-btn">{{ t("nav.search") }}</button>
        </form>

        <div class="mokka-top-actions">
          <span v-if="roleLabel" class="mokka-role-pill">{{ roleLabel }}</span>
          <button
            type="button"
            class="mokka-avatar"
            :title="userDisplayName"
            :aria-label="t('nav.account', { name: userDisplayName })"
            :aria-expanded="profileMenuOpen"
            @click.stop="profileMenuOpen = !profileMenuOpen"
          >
            {{ userInitials }}
          </button>

          <div v-if="profileMenuOpen" class="mokka-profile-menu">
            <div class="mokka-profile-header">
              <strong>{{ userDisplayName }}</strong>
              <span v-if="authStore.principal">{{ authStore.principal.email }}</span>
              <span>{{ roleLabel }}</span>
            </div>
            <RouterLink
              v-if="authStore.provider === 'local'"
              :to="{ name: 'password', query: { redirect: route.fullPath } }"
              class="mokka-menu-item"
              @click="profileMenuOpen = false"
            >
              {{ t("password.title") }}
            </RouterLink>
            <button type="button" class="mokka-menu-item" @click="cycleTheme">
              {{ t("nav.theme") }}: {{ themeLabel }}
            </button>
            <button type="button" class="mokka-menu-item" @click="toggleLocale">
              {{ t("nav.language") }}: {{ preferences.locale === "de-DE" ? "Deutsch" : "English" }}
            </button>
            <button
              v-if="notifications?.mail_enabled"
              type="button"
              class="mokka-menu-item"
              @click="saveNotifications({ digest_enabled: !notifications.digest_enabled })"
            >
              {{ t("tasks.digest") }}: {{ t(notifications.digest_enabled ? "tasks.digestOn" : "tasks.digestOff") }}
            </button>
            <button
              v-if="authStore.isAuthenticated"
              type="button"
              class="mokka-menu-item mokka-menu-item--danger"
              @click="handleLogout"
            >
              {{ t("nav.signOut") }}
            </button>
          </div>
        </div>
      </header>

      <div class="mokka-workspace-frame">
        <main class="mokka-main-panel">
          <RouterView />
        </main>
      </div>
    </div>
  </div>

  <ConfirmDialog />
</template>

<style scoped lang="scss">
.nav-count {
  margin-left: auto;
  padding: 0.05rem 0.45rem;
  border-radius: 999px;
  background: var(--accent-soft);
  color: var(--accent-text);
  font-size: 0.72rem;
  font-weight: 600;
}

.mokka-nav-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  flex-shrink: 0;
}
</style>
