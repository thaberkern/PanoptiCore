import { computed, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import type { LandscapeSelection } from "@/api/client";
import { type LandscapeChangesDTO, roadmapApi } from "@/api/roadmap";
import { useAuthStore } from "@/stores/auth";
import { today } from "@/utils/roadmap";

export type LandscapeMark = "added" | "changed";

/** Date and scenario of maps, diagrams and impact analysis. Both are part of the URL. */
export function useLandscape(onChange: () => unknown) {
  const route = useRoute();
  const router = useRouter();
  const authStore = useAuthStore();
  const text = (value: unknown) => (typeof value === "string" ? value : "");

  const selection = computed<LandscapeSelection>(() => {
    const at = text(route.query.at);
    const scenario = text(route.query.scenario);
    return { ...(at > today() && { at }), ...(scenario && { scenario }) };
  });
  const isPlanned = computed(() => Boolean(selection.value.at || selection.value.scenario));
  const changes = ref<LandscapeChangesDTO | null>(null);
  const scenarioName = ref("");

  async function loadChanges() {
    const current = selection.value;
    changes.value = null;
    scenarioName.value = "";
    if (!authStore.accessToken || !isPlanned.value) return;
    try {
      const [found, scenario] = await Promise.all([
        roadmapApi.differences(authStore.accessToken, current),
        current.scenario ? roadmapApi.scenario(authStore.accessToken, current.scenario) : null,
      ]);
      if (current !== selection.value) return;
      changes.value = found;
      scenarioName.value = scenario?.name ?? "";
    } catch {
      // The page itself shows why this landscape is not available.
    }
  }

  const marks = computed(
    () =>
      new Map<string, LandscapeMark>([
        ...(changes.value?.changed ?? []).map((a) => [a.id, "changed"] as const),
        ...(changes.value?.added ?? []).map((a) => [a.id, "added"] as const),
      ]),
  );

  function select(next: LandscapeSelection) {
    void router.replace({ query: { ...route.query, at: next.at || undefined, scenario: next.scenario || undefined } });
  }

  void loadChanges();
  watch(
    () => JSON.stringify(selection.value),
    () => {
      void loadChanges();
      onChange();
    },
  );
  return { selection, isPlanned, changes, scenarioName, marks, select };
}
