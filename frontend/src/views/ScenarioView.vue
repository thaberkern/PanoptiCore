<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { roadmapApi, type ScenarioDTO, type ScenarioStatus } from "@/api/roadmap";
import PageHeader from "@/components/PageHeader.vue";
import ChangeList from "@/components/roadmap/ChangeList.vue";
import ScenarioDialog from "@/components/roadmap/ScenarioDialog.vue";
import { HButton, HTag } from "@/components/ui";
import { confirmDelete } from "@/composables/confirmDelete";
import { useAction } from "@/composables/useAction";
import { confirmDialog } from "@/composables/useConfirm";
import { useAuthStore } from "@/stores/auth";
import { formatDate } from "@/utils/format";
import { scenarioColor } from "@/utils/roadmap";

const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const authStore = useAuthStore();
const { busy, error, status, run } = useAction();
const scenario = ref<ScenarioDTO | null>(null);
const dialog = ref<"edit" | "copy" | null>(null);
const id = computed(() => String(route.params.id));
const isDraft = computed(() => scenario.value?.status === "Draft");

const load = () => run(async (token) => (scenario.value = await roadmapApi.scenario(token, id.value)), status.value);
watch(id, load, { immediate: true });

async function setStatus(next: ScenarioStatus) {
  const current = scenario.value;
  if (!current) return;
  if (next === "Rejected") {
    const ok = await confirmDialog({
      title: t("roadmap.scenario.rejectTitle", { name: current.name }),
      message: t("roadmap.scenario.rejectText"),
      confirmLabel: t("roadmap.scenario.reject"),
      danger: true,
    });
    if (!ok) return;
  }
  await run(async (token) => (scenario.value = await roadmapApi.updateScenario(token, current, { status: next })), t("roadmap.saved"));
}
async function approve() {
  const current = scenario.value;
  if (!current) return;
  const ok = await confirmDialog({
    title: t("roadmap.scenario.approveTitle", { name: current.name }),
    message: t("roadmap.scenario.approveText", { count: current.changes_count }),
    confirmLabel: t("roadmap.scenario.approve"),
  });
  if (ok) await run(async (token) => (scenario.value = await roadmapApi.approveScenario(token, current)));
}
async function remove() {
  if (!scenario.value || !(await confirmDelete(scenario.value.name))) return;
  if (await run((token) => roadmapApi.deleteScenario(token, id.value))) await router.push({ path: "/roadmap", query: { tab: "scenarios" } });
}
function onSaved(saved: ScenarioDTO) {
  dialog.value = null;
  if (saved.id === id.value) scenario.value = saved;
  else void router.push(`/scenarios/${saved.id}`);
}
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="scenario?.name ?? t('roadmap.scenarios')" :subtitle="scenario?.description || undefined">
      <template #crumbs>
        <RouterLink :to="{ path: '/roadmap', query: { tab: 'scenarios' } }">{{ t("roadmap.scenarios") }}</RouterLink>
      </template>
      <template v-if="scenario" #meta>
        <HTag :label="t(`roadmap.scenario.status.${scenario.status}`)" :color="scenarioColor(scenario.status)" />
        <span class="pc-muted">{{ t("roadmap.scenario.targetDate") }}: {{ formatDate(scenario.target_date, locale) }}</span>
        <span v-if="scenario.owner" class="pc-muted">{{ t("roadmap.owner") }}: {{ scenario.owner.name }}</span>
        <span v-if="scenario.editors.length > 0" class="pc-muted">{{ t("roadmap.scenario.editors") }}: {{ scenario.editors.map((e) => e.name).join(", ") }}</span>
      </template>
      <template v-if="scenario" #actions>
        <HButton v-if="authStore.canEdit" :label="t('roadmap.scenario.copy')" variant="ghost" @click="dialog = 'copy'" />
        <HButton v-if="scenario.can_edit && scenario.status !== 'Approved'" :label="t('common.delete')" variant="ghost" @click="remove" />
        <template v-if="scenario.can_edit">
          <template v-if="isDraft">
            <HButton :label="t('common.edit')" variant="secondary" @click="dialog = 'edit'" />
            <HButton :label="t('roadmap.scenario.submit')" :disabled="scenario.changes_count === 0" :loading="busy" @click="setStatus('InReview')" />
          </template>
          <HButton v-else-if="scenario.status !== 'Approved'" :label="t('roadmap.scenario.withdraw')" variant="secondary" @click="setStatus('Draft')" />
        </template>
        <template v-if="scenario.status === 'InReview' && authStore.canDelete">
          <HButton :label="t('roadmap.scenario.reject')" variant="secondary" @click="setStatus('Rejected')" />
          <HButton :label="t('roadmap.scenario.approve')" :disabled="scenario.outdated_count > 0" :loading="busy" @click="approve" />
        </template>
      </template>
    </PageHeader>

    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <template v-if="scenario">
      <p v-if="scenario.status === 'Approved'" class="pc-alert pc-alert--ok">
        {{ t("roadmap.scenario.approved") }}
        <RouterLink v-if="scenario.initiative_id" :to="{ path: `/inventory/${scenario.initiative_id}`, query: { tab: 'roadmap' } }">{{ t("roadmap.scenario.toInitiative") }}</RouterLink>
      </p>
      <p v-else-if="scenario.outdated_count > 0" class="pc-alert pc-alert--warn">
        {{ t("roadmap.scenario.outdated", { count: scenario.outdated_count }, scenario.outdated_count) }}
      </p>
      <nav v-if="scenario.status !== 'Approved'" class="pc-chips" :aria-label="t('roadmap.view')">
        <RouterLink class="pc-chip scenario-link" :to="{ path: '/roadmap/compare', query: { ids: `today,initiatives,${scenario.id}` } }">{{ t("roadmap.scenario.compare") }}</RouterLink>
        <RouterLink class="pc-chip scenario-link" :to="{ path: '/capabilities', query: { scenario: scenario.id } }">{{ t("roadmap.scenario.showMap") }}</RouterLink>
        <RouterLink class="pc-chip scenario-link" :to="{ path: '/arm-diagrams', query: { scenario: scenario.id } }">{{ t("nav.armDiagrams") }}</RouterLink>
      </nav>
      <ChangeList
        :changes="scenario.changes ?? []"
        :owner="{ kind: 'scenarios', id: scenario.id, date: scenario.target_date }"
        :can-edit="scenario.can_edit && isDraft"
        @changed="load"
      />
    </template>
    <ScenarioDialog
      v-if="dialog && scenario"
      :scenario="dialog === 'edit' ? scenario : undefined"
      :copy-of="dialog === 'copy' ? scenario : undefined"
      @close="dialog = null"
      @saved="onSaved"
    />
  </div>
</template>

<style scoped lang="scss">
.scenario-link {
  text-decoration: none;
}
</style>
