import { createRouter, createWebHistory } from "vue-router";
import { isTokenExpired, useAuthStore } from "@/stores/auth";
import DashboardView from "@/views/DashboardView.vue";
import LoginView from "@/views/LoginView.vue";

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: LoginView, meta: { public: true } },
    { path: "/password", name: "password", component: () => import("@/views/ChangePasswordView.vue") },
    { path: "/", name: "dashboard", component: DashboardView },
    {
      path: "/inventory",
      name: "inventory",
      component: () => import("@/views/InventoryView.vue"),
    },
    {
      path: "/inventory/:id",
      name: "component-detail",
      component: () => import("@/views/ComponentDetailView.vue"),
    },
    {
      path: "/arm-diagrams",
      name: "arm-diagrams",
      component: () => import("@/views/ArmDiagramView.vue"),
    },
    {
      path: "/capabilities",
      name: "capabilities",
      component: () => import("@/views/CapabilityMapView.vue"),
    },
    {
      path: "/organization",
      name: "organization",
      component: () => import("@/views/OrganizationView.vue"),
    },
    {
      path: "/technologies",
      name: "technologies",
      component: () => import("@/views/TechnologiesView.vue"),
    },
    { path: "/roadmap", name: "roadmap", component: () => import("@/views/RoadmapView.vue") },
    { path: "/roadmap/compare", name: "scenario-compare", component: () => import("@/views/ScenarioCompareView.vue") },
    { path: "/scenarios/:id", name: "scenario", component: () => import("@/views/ScenarioView.vue") },
    { path: "/tasks", name: "tasks", component: () => import("@/views/TasksView.vue") },
    { path: "/surveys/:id/answer", name: "survey-answer", component: () => import("@/views/SurveyAnswerView.vue") },
    { path: "/surveys/:id/edit", name: "survey-edit", component: () => import("@/views/SurveyEditView.vue") },
    { path: "/surveys/:id", name: "survey-results", component: () => import("@/views/SurveyResultsView.vue") },
    {
      path: "/adrs",
      name: "adrs",
      component: () => import("@/views/AdrListView.vue"),
    },
    {
      path: "/admin",
      name: "admin",
      component: () => import("@/views/AdminView.vue"),
    },
  ],
});

router.beforeEach(async (to) => {
  const authStore = useAuthStore();
  if (!authStore.isAuthenticated) {
    authStore.restoreSession();
    if (!isTokenExpired(authStore.accessToken)) void authStore.syncPrincipal();
  }
  if (!to.meta.public) {
    if (!authStore.isAuthenticated) {
      return { name: "login", query: { redirect: to.fullPath } };
    }
    if (isTokenExpired(authStore.accessToken)) {
      const refreshed = await authStore.refreshSession();
      if (!refreshed) {
        authStore.clearSession();
        return {
          name: "login",
          query: { reason: "session_expired", redirect: to.fullPath },
        };
      }
    }
    if (authStore.principal?.mustChangePassword && to.name !== "password") {
      return { name: "password", query: { redirect: to.fullPath } };
    }
    if (to.name === "admin" && !authStore.canManageKpis) {
      return { name: "dashboard" };
    }
  }
  return true;
});
