<script setup lang="ts">
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxInput, OnyxPageLayout } from "sit-onyx";
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const authStore = useAuthStore();
const route = useRoute();
const router = useRouter();

const email = ref("admin" + "@" + "panopticore.local");
const password = ref("admin123");
const errorMessage = ref("");
const loading = ref(false);

const sessionExpired = computed(() => route.query.reason === "session_expired");

function resolveSafeRedirect(): string {
  const raw = route.query.redirect;
  if (typeof raw === "string" && raw.startsWith("/") && !raw.startsWith("//") && !raw.startsWith("/login")) {
    return raw;
  }
  return "/inventory";
}

async function handleSubmit() {
  errorMessage.value = "";
  loading.value = true;
  try {
    await authStore.loginLocal(email.value, password.value);
    await router.replace(resolveSafeRedirect());
  } catch (err) {
    errorMessage.value = err instanceof Error ? err.message : t("login.failed");
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <OnyxPageLayout>
    <div class="login-wrapper">
      <OnyxCard class="login-card">
        <OnyxHeadline is="h1">{{ t("login.title") }}</OnyxHeadline>
        <p class="login-card__subtitle">
          {{ t("login.authProvider") }}: <strong>{{ authStore.provider }}</strong>
        </p>

        <p v-if="sessionExpired" class="login-card__notice" role="alert">
          {{ t("login.sessionExpired") }}
        </p>

        <form v-if="authStore.provider === 'local'" class="login-form" @submit.prevent="handleSubmit">
          <OnyxInput v-model="email" :label="t('login.email')" type="email" required />
          <OnyxInput v-model="password" :label="t('login.password')" type="password" required />
          <p v-if="errorMessage" class="login-form__error">{{ errorMessage }}</p>
          <OnyxButton :label="t('login.submit')" type="submit" :loading="loading" />
        </form>

        <div v-else class="login-form">
          <p>{{ t("login.ssoConfigured") }}</p>
          <OnyxButton :label="t('login.ssoContinue')" type="button" />
        </div>
      </OnyxCard>
    </div>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.login-wrapper {
  display: flex;
  justify-content: center;
  padding-top: var(--onyx-spacing-2xl);
}

.login-card {
  width: 100%;
  max-width: 26rem;

  &__subtitle {
    margin-bottom: var(--onyx-spacing-md);
    color: var(--onyx-color-text-icons-neutral-medium);
  }

  &__notice {
    margin: 0 0 var(--onyx-spacing-md);
    padding: var(--onyx-spacing-xs) var(--onyx-spacing-sm);
    border-radius: var(--onyx-radius-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-base-warning-500);
    background: var(--onyx-color-base-warning-100);
    color: var(--onyx-color-text-icons-neutral-intense);
    font-size: 0.875rem;
  }
}

.login-form {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-md);

  &__error {
    color: var(--onyx-color-text-icons-danger-intense);
    margin: 0;
  }
}
</style>
