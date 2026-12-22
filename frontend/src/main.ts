import "@vue-flow/core/dist/style.css";
import "@vue-flow/core/dist/theme-default.css";
import "@vue-flow/controls/dist/style.css";
import "@vue-flow/minimap/dist/style.css";
import "@/styles/main.scss";

import { createPinia } from "pinia";
import { createApp } from "vue";
import App from "./App.vue";
import { registerAuthInterceptor } from "./api/client";
import { i18n } from "./i18n";
import { router } from "./router";
import { useAuthStore } from "./stores/auth";
import { usePreferencesStore } from "./stores/preferences";

const pinia = createPinia();

const app = createApp(App);
app.use(pinia);
app.use(router);
app.use(i18n);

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
