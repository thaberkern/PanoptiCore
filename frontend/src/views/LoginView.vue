<script setup lang="ts">
import { computed, ref, watchEffect } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { ApiError } from "@/api/client";
import { safeRedirect } from "@/utils/redirect";
import { useAuthStore } from "@/stores/auth";
import { usePreferencesStore } from "@/stores/preferences";

const { t } = useI18n();
const authStore = useAuthStore();
const preferences = usePreferencesStore();
const route = useRoute();
const router = useRouter();

// The seeded development account, never offered in production builds.
const email = ref(import.meta.env.DEV ? "admin" + "@" + "panopticore.local" : "");
const password = ref(import.meta.env.DEV ? "admin123" : "");
const errorMessage = ref("");
const loading = ref(false);

const sessionExpired = computed(() => route.query.reason === "session_expired");

watchEffect(() => {
  document.title = `${t("login.submit")} · PanoptiCore`;
});

async function handleSubmit() {
  errorMessage.value = "";
  loading.value = true;
  try {
    await authStore.loginLocal(email.value, password.value);
    await router.replace(safeRedirect(route.query.redirect, "/inventory"));
  } catch (err) {
    errorMessage.value = err instanceof ApiError && err.status === 401 ? t("login.invalid") : t("login.failed");
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <div class="mokka-auth-wrap">
    <div class="mokka-auth-brand">
      <img src="/favicon.svg" alt="PanoptiCore" />
      <span><b>Panopti</b><span class="wave">Core</span></span>
    </div>

    <div class="mokka-login-card">
      <h1 class="login-title">{{ t("login.title") }}</h1>
      <p class="login-subtitle">
        {{ t("login.authProvider") }}: <strong>{{ authStore.provider }}</strong>
      </p>

      <div v-if="sessionExpired" class="mokka-alert mokka-alert--warn" role="alert">
        {{ t("login.sessionExpired") }}
      </div>

      <form v-if="authStore.provider === 'local'" class="login-form" @submit.prevent="handleSubmit">
        <label class="login-field">
          <span>{{ t("login.email") }}</span>
          <input v-model="email" type="email" required autocomplete="username" />
        </label>

        <label class="login-field">
          <span>{{ t("login.password") }}</span>
          <input v-model="password" type="password" required autocomplete="current-password" />
        </label>

        <div v-if="errorMessage" class="mokka-alert mokka-alert--err" role="alert">
          {{ errorMessage }}
        </div>

        <button type="submit" class="mokka-btn-primary login-submit" :disabled="loading">
          {{ loading ? "..." : t("login.submit") }}
        </button>
      </form>

      <div v-else class="login-form">
        <p class="login-subtitle">{{ t("login.ssoConfigured") }}</p>
        <button type="button" class="mokka-btn-primary login-submit">
          {{ t("login.ssoContinue") }}
        </button>
      </div>
    </div>

    <div class="login-langs">
      <button
        type="button"
        class="mokka-btn-outline login-lang-btn"
        :class="{ active: preferences.locale === 'de-DE' }"
        @click="preferences.locale = 'de-DE'"
      >
        DE
      </button>
      <button
        type="button"
        class="mokka-btn-outline login-lang-btn"
        :class="{ active: preferences.locale === 'en-US' }"
        @click="preferences.locale = 'en-US'"
      >
        EN
      </button>
    </div>
  </div>
</template>

<style scoped lang="scss">
.login-title {
  font-size: 1.35rem;
  margin: 0 0 0.3rem;
  color: var(--foreground);
}

.login-subtitle {
  margin: 0 0 1.15rem;
  font-size: 0.875rem;
  color: var(--muted);
}

.login-form {
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
}

.login-field {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  font-size: 0.825rem;
  font-weight: 500;
  color: var(--foreground);

  input {
    width: 100%;
    padding: 0.55rem 0.75rem;
    border-radius: 8px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--foreground);
    font: inherit;
    font-size: 0.875rem;
    transition: border-color 0.15s, box-shadow 0.15s;

    &:focus {
      outline: none;
      border-color: var(--accent-strong);
      box-shadow: var(--focus-ring);
    }
  }
}

.login-submit {
  width: 100%;
  margin-top: 0.25rem;
}

.login-langs {
  display: flex;
  gap: 0.35rem;
}

.login-lang-btn {
  padding: 0.3rem 0.65rem;
  font-size: 0.78rem;

  &.active {
    background: var(--accent-soft);
    border-color: var(--accent-strong);
    color: var(--accent-text);
  }
}
</style>
