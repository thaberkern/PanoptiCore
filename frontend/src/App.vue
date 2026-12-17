<script setup lang="ts">
import { iconLogin, iconLogout } from "@sit-onyx/icons";
import {
  OnyxAppLayout,
  OnyxColorSchemeMenuItem,
  OnyxLanguageMenuItem,
  OnyxMenuItem,
  OnyxNavBar,
  OnyxNavItem,
  OnyxTag,
  OnyxUserMenu,
  type SelectDialogOption,
} from "sit-onyx";
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import {
  iconAdminDuotone,
  iconArmDiagramDuotone,
  iconCapabilityMapDuotone,
  iconDashboardDuotone,
  iconInventoryDuotone,
} from "@/assets/duotoneIcons";
import type { SupportedLocale } from "@/i18n";
import { useAuthStore } from "@/stores/auth";
import { usePreferencesStore } from "@/stores/preferences";

const { t } = useI18n();
const authStore = useAuthStore();
const preferences = usePreferencesStore();
const router = useRouter();

const sidebarExpanded = ref(true);
const appVersion = typeof __APP_VERSION__ !== "undefined" ? __APP_VERSION__ : "0.7.0";

const languageOptions: SelectDialogOption<SupportedLocale>[] = [
  { value: "de-DE", label: "Deutsch" },
  { value: "en-US", label: "English" },
];

const userMenuName = computed(
  () => authStore.principal?.displayName ?? t("nav.guestUser"),
);

const userMenuDescription = computed(() => {
  if (!authStore.principal) return t("nav.settings");
  return `${authStore.principal.email} (${authStore.principal.roles.join(", ")})`;
});

async function handleLogout() {
  authStore.clearSession();
  await router.push("/login");
}
</script>

<template>
  <OnyxAppLayout nav-bar-alignment="left">
    <template #navBar>
      <OnyxNavBar
        v-model:expanded="sidebarExpanded"
        app-name="PanotpiCore"
        logo-url="/favicon.svg"
        orientation="vertical"
      >
        <OnyxNavItem :label="t('nav.dashboard')" link="/" :icon="iconDashboardDuotone" />
        <OnyxNavItem :label="t('nav.inventory')" link="/inventory" :icon="iconInventoryDuotone" />
        <OnyxNavItem :label="t('nav.armDiagrams')" link="/arm-diagrams" :icon="iconArmDiagramDuotone" />
        <OnyxNavItem :label="t('nav.capabilities')" link="/capabilities" :icon="iconCapabilityMapDuotone" />
        <OnyxNavItem
          v-if="authStore.hasRole('Admin')"
          :label="t('nav.admin')"
          link="/admin"
          :icon="iconAdminDuotone"
        />

        <template #contextArea>
          <div class="sidebar-version">
            <OnyxTag :label="`v${appVersion}`" color="neutral" density="compact" />
          </div>

          <OnyxUserMenu :full-name="userMenuName" :description="userMenuDescription">
            <OnyxColorSchemeMenuItem v-model="preferences.colorScheme" />
            <OnyxLanguageMenuItem v-model="preferences.locale" :options="languageOptions" />
            <OnyxMenuItem
              v-if="authStore.isAuthenticated"
              :label="t('nav.signOut')"
              :icon="iconLogout"
              color="danger"
              @click="handleLogout"
            />
            <OnyxMenuItem
              v-else
              :label="t('nav.signIn')"
              :icon="iconLogin"
              link="/login"
            />
          </OnyxUserMenu>
        </template>
      </OnyxNavBar>
    </template>

    <RouterView />
  </OnyxAppLayout>
</template>

<style scoped lang="scss">
.sidebar-version {
  display: flex;
  align-items: center;
  padding: var(--onyx-spacing-2xs) var(--onyx-spacing-xs);
}
</style>
