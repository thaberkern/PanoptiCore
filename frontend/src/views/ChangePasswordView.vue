<script setup lang="ts">
import { computed, ref, watchEffect } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { ApiError } from "@/api/client";
import { HButton, HInput } from "@/components/ui";
import { useAuthStore } from "@/stores/auth";
import { safeRedirect } from "@/utils/redirect";

const MIN_LENGTH = 12;
const MAX_BYTES = 72;

const { t } = useI18n();
const authStore = useAuthStore();
const route = useRoute();
const router = useRouter();

const current = ref("");
const next = ref("");
const repeated = ref("");
const errorMessage = ref("");
const saving = ref(false);

/** First login with a one-time password: there is no way around setting an own one. */
const required = computed(() => authStore.principal?.mustChangePassword ?? false);

watchEffect(() => {
  document.title = `${t("password.title")} · PanoptiCore`;
});

function validate(): string {
  if (Array.from(next.value).length < MIN_LENGTH) return t("password.tooShort", { min: MIN_LENGTH });
  if (new TextEncoder().encode(next.value).length > MAX_BYTES) return t("password.tooLong");
  if (next.value === current.value) return t("password.unchanged");
  if (next.value !== repeated.value) return t("password.mismatch");
  return "";
}

async function submit() {
  errorMessage.value = validate();
  if (errorMessage.value) return;
  saving.value = true;
  try {
    await authStore.changePassword(current.value, next.value);
    await router.replace(safeRedirect(route.query.redirect, "/"));
  } catch (err) {
    errorMessage.value =
      err instanceof ApiError && err.status === 400 ? t("password.wrongCurrent") : t("password.failed");
  } finally {
    saving.value = false;
  }
}

async function cancel() {
  if (required.value) {
    authStore.clearSession();
    await router.replace("/login");
  } else {
    await router.replace(safeRedirect(route.query.redirect, "/"));
  }
}
</script>

<template>
  <div class="mokka-app mokka-auth-wrap">
    <div class="mokka-auth-brand">
      <img src="/favicon.svg" alt="PanoptiCore" />
      <span><b>Panopti</b><span class="wave">Core</span></span>
    </div>

    <form class="mokka-login-card password" @submit.prevent="submit">
      <h1 class="password__title">{{ required ? t("password.firstTitle") : t("password.title") }}</h1>
      <p v-if="required" class="pc-hint">{{ t("password.firstHint") }}</p>
      <!-- Lets password managers assign the new password to the account. -->
      <input type="text" :value="authStore.principal?.email" autocomplete="username" hidden readonly />
      <HInput
        v-model="current"
        :label="required ? t('password.oneTime') : t('password.current')"
        type="password"
        autocomplete="current-password"
        required
      />
      <HInput
        v-model="next"
        :label="t('password.next')"
        :hint="t('password.rule', { min: MIN_LENGTH })"
        type="password"
        autocomplete="new-password"
        required
      />
      <HInput v-model="repeated" :label="t('password.repeat')" type="password" autocomplete="new-password" required />
      <p v-if="errorMessage" class="pc-alert pc-alert--err" role="alert">{{ errorMessage }}</p>
      <div class="pc-form-actions">
        <HButton :label="required ? t('nav.signOut') : t('common.cancel')" variant="secondary" @click="cancel" />
        <HButton :label="t('password.submit')" type="submit" :loading="saving" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.password {
  display: flex;
  flex-direction: column;
  gap: 0.9rem;

  &__title {
    margin: 0;
    font-size: 1.35rem;
    color: var(--foreground);
  }
}
</style>
