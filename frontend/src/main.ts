import "@fontsource-variable/source-code-pro";
import "@fontsource-variable/source-sans-3";
import "sit-onyx/style.css";
import "sit-onyx/global.css";
import "@vue-flow/core/dist/style.css";
import "@vue-flow/core/dist/theme-default.css";
import "@/styles/main.scss";

import { createPinia } from "pinia";
import { createOnyx } from "sit-onyx";
import onyxDE from "sit-onyx/locales/de-DE.json";
import { createApp } from "vue";
import App from "./App.vue";
import { registerAuthInterceptor } from "./api/client";
import { i18n } from "./i18n";
import { router } from "./router";
import { useAuthStore } from "./stores/auth";
import { usePreferencesStore } from "./stores/preferences";

const pinia = createPinia();

const onyx = createOnyx({
  router,
  i18n: {
    locale: i18n.global.locale,
    messages: {
      "de-DE": onyxDE,
    },
  },
});

const app = createApp(App);
app.use(pinia);
app.use(router);
app.use(i18n);
app.use(onyx);

const authStore = useAuthStore(pinia);
registerAuthInterceptor({
  onRefresh: () => authStore.refreshSession(),
  onUnauthorized: () => {
    authStore.clearSession();
    const current = router.currentRoute.value;
    if (current.name !== "login") {
      void router.replace({
        name: "login",
        query: {
          reason: "session_expired",
          redirect: current.fullPath,
        },
      });
    }
  },
});

const preferences = usePreferencesStore(pinia);
preferences.init();

app.mount("#app");
