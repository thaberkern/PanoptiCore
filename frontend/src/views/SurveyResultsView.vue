<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import { type GroupDTO, type ProposalDTO, type SurveyResultsDTO, surveysApi } from "@/api/tasks";
import PageHeader from "@/components/PageHeader.vue";
import ProgressBar from "@/components/surveys/ProgressBar.vue";
import { HButton, HTab, HTable, HTabs, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { confirmDialog } from "@/composables/useConfirm";
import { useAuthStore } from "@/stores/auth";
import { downloadFile } from "@/utils/download";
import { formatDate } from "@/utils/format";
import { answerText, questionLabel } from "@/utils/tasks";

const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const authStore = useAuthStore();
const { busy, error, status, run } = useAction();

const id = String(route.params.id);
const results = ref<SurveyResultsDTO | null>(null);
const tab = ref("progress");
const entryStatus = ref("");
const selected = ref<string[]>([]);
const dueOn = ref("");

const survey = computed(() => results.value?.survey);
const isRunning = computed(() => survey.value?.status === "Running");
const groups = computed(() =>
  results.value
    ? ([
        ["surveys.byDomain", results.value.domains],
        ["surveys.byTeam", results.value.teams],
        ["surveys.byPerson", results.value.people],
      ] as [string, GroupDTO[]][])
    : [],
);

async function load(token: string, more = false) {
  const next = await surveysApi.results(token, id, { status: entryStatus.value, offset: more ? results.value?.entries.length : 0 });
  if (next.survey.status === "Draft") {
    await router.replace(`/surveys/${id}/edit`);
    return;
  }
  results.value = more && results.value ? { ...next, entries: [...results.value.entries, ...next.entries] } : next;
  dueOn.value = next.survey.due_on;
  selected.value = [];
}
onMounted(() => run((token) => load(token)));
watch(entryStatus, () => run((token) => load(token)));

const act = (action: (token: string) => Promise<unknown>, message: string) =>
  run(async (token) => {
    await action(token);
    await load(token);
  }, message);

async function end() {
  const ok = await confirmDialog({ title: t("surveys.endTitle"), message: t("surveys.endText"), confirmLabel: t("surveys.end"), danger: true });
  if (ok) await act((token) => surveysApi.close(token, id), t("surveys.endedMsg"));
}
async function remove() {
  const ok = await confirmDialog({
    title: t("common.confirmDeleteTitle", { name: survey.value?.title ?? "" }),
    message: t("surveys.deleteText"),
    confirmLabel: t("common.delete"),
    danger: true,
  });
  if (!ok) return;
  await run(async (token) => {
    await surveysApi.remove(token, id);
    await router.push({ path: "/tasks", query: { tab: "surveys" } });
  });
}
const exportCsv = () => run(async (token) => downloadFile(await surveysApi.csv(token, id), `${survey.value?.title ?? "survey"}.csv`, "text/csv"));

const keyOf = (p: ProposalDTO) => `${p.item_id}/${p.question_id}`;
const allSelected = computed({
  get: () => selected.value.length > 0 && selected.value.length === results.value?.proposals.length,
  set: (value: boolean) => (selected.value = value ? (results.value?.proposals ?? []).map(keyOf) : []),
});
function decide(accept: boolean) {
  const items = (results.value?.proposals ?? [])
    .filter((p) => selected.value.includes(keyOf(p)))
    .map(({ item_id, question_id }) => ({ item_id, question_id }));
  return act((token) => surveysApi.decide(token, id, items, accept), t("surveys.decided"));
}
const questionOf = (questionId: string) => results.value?.questions.find((q) => q.id === questionId);
const shown = (text: string, questionId: string) => {
  const q = questionOf(questionId);
  return (q ? answerText(text, q) : text) || t("surveys.emptyValue");
};
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="survey?.title ?? t('surveys.title')">
      <template #crumbs>
        <RouterLink :to="{ path: '/tasks', query: { tab: 'surveys' } }">{{ t("surveys.title") }}</RouterLink>
      </template>
      <template v-if="survey" #meta>
        <HTag :label="t(`surveys.status.${survey.status}`)" :color="isRunning ? 'success' : 'neutral'" />
        <HTag v-if="results?.overdue" :label="t('surveys.overdue')" color="danger" />
        <span class="pc-muted">
          {{ t("surveys.due", { date: formatDate(survey.due_on, locale) }) }}
          <template v-if="survey.creator">· {{ t("surveys.by", { name: survey.creator.name }) }}</template>
        </span>
      </template>
      <template v-if="survey" #actions>
        <HButton v-if="authStore.isAdmin" :label="t('common.delete')" variant="ghost" :disabled="busy" @click="remove" />
        <HButton :label="t('surveys.export')" variant="secondary" :disabled="busy" @click="exportCsv" />
        <template v-if="isRunning">
          <HButton :label="t('surveys.remind')" variant="secondary" :disabled="busy" @click="act((token) => surveysApi.remind(token, id), t('surveys.reminded'))" />
          <HButton :label="t('surveys.end')" variant="secondary" :disabled="busy" @click="end" />
        </template>
      </template>
    </PageHeader>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>

    <HTabs v-if="results && survey" v-model="tab" :label="t('surveys.title')">
      <HTab value="progress" :label="t('surveys.tabProgress')">
        <div class="pc-page">
          <div class="results__top">
            <ProgressBar :progress="survey.progress" />
            <form
              v-if="isRunning"
              class="pc-toolbar"
              @submit.prevent="act((token) => surveysApi.update(token, id, { due_on: dueOn, version: survey!.version }), t('surveys.extended'))"
            >
              <label class="pc-toolbar__label">
                {{ t("surveys.dueOn") }} <input v-model="dueOn" type="date" class="pc-input" :min="survey.due_on" required />
              </label>
              <HButton :label="t('surveys.extend')" type="submit" variant="secondary" size="sm" :disabled="busy || dueOn === survey.due_on" />
            </form>
          </div>
          <div class="results__groups">
            <section v-for="[title, list] in groups" :key="title" class="pc-section">
              <h2 class="pc-section__title">{{ t(title) }}</h2>
              <ul>
                <li v-for="group in list" :key="group.id">
                  <span>{{ group.name || t("surveys.none") }}</span>
                  <ProgressBar :progress="group" />
                </li>
              </ul>
            </section>
          </div>
        </div>
      </HTab>

      <HTab value="answers" :label="t('surveys.tabAnswers')">
        <div class="results__groups">
          <section v-for="q in results.questions" :key="q.id" class="pc-section">
            <h2 class="pc-section__title">{{ questionLabel(q) }}</h2>
            <p v-if="q.answered + q.unknown === 0" class="pc-hint">{{ t("surveys.noAnswers") }}</p>
            <ul class="results__values">
              <li v-for="value in q.values" :key="value.text">
                <span>{{ answerText(value.text, q) || t("surveys.emptyValue") }}</span>
                <span class="results__bar" aria-hidden="true"><i :style="{ width: `${(value.count / Math.max(1, q.answered)) * 100}%` }" /></span>
                <strong>{{ value.count }}</strong>
              </li>
            </ul>
            <p v-if="q.more" class="pc-hint">{{ t("surveys.moreValues", { count: q.more }) }}</p>
            <p v-if="q.unknown" class="pc-hint">{{ t("surveys.unknownCount", { count: q.unknown }) }}</p>
          </section>
        </div>
      </HTab>

      <HTab value="proposals" :label="t('surveys.tabProposals', { count: results.proposals.length })">
        <div class="pc-page">
          <div v-if="selected.length > 0" class="pc-toolbar">
            <HButton :label="t('surveys.acceptSelected', { count: selected.length })" :disabled="busy" @click="decide(true)" />
            <HButton :label="t('surveys.rejectSelected', { count: selected.length })" variant="secondary" :disabled="busy" @click="decide(false)" />
          </div>
          <HTable :is-empty="results.proposals.length === 0">
            <template #head>
              <tr>
                <th><input v-model="allSelected" type="checkbox" :aria-label="t('surveys.allStatus')" /></th>
                <th>{{ t("tasks.factSheet") }}</th>
                <th>{{ t("surveys.question") }}</th>
                <th>{{ t("surveys.currentValue") }}</th>
                <th>{{ t("surveys.proposal") }}</th>
                <th>{{ t("surveys.byPerson") }}</th>
              </tr>
            </template>
            <tr v-for="p in results.proposals" :key="keyOf(p)">
              <td><input v-model="selected" type="checkbox" :value="keyOf(p)" :aria-label="t('surveys.selectProposal', { name: p.component.name })" /></td>
              <td><RouterLink :to="`/inventory/${p.component.id}`" class="pc-name-link">{{ p.component.name }}</RouterLink></td>
              <td>{{ questionOf(p.question_id) ? questionLabel(questionOf(p.question_id)!) : p.question }}</td>
              <td class="pc-muted">{{ shown(p.current, p.question_id) }}</td>
              <td><strong>{{ shown(p.text, p.question_id) }}</strong></td>
              <td>{{ p.person?.name ?? "—" }}</td>
            </tr>
            <template #empty><p class="pc-empty pc-empty__text">{{ t("surveys.noProposals") }}</p></template>
          </HTable>
        </div>
      </HTab>

      <HTab value="entries" :label="t('surveys.tabEntries')">
        <div class="pc-page">
          <div class="pc-toolbar">
            <select v-model="entryStatus" :aria-label="t('surveys.progress')">
              <option value="">{{ t("surveys.allStatus") }}</option>
              <option v-for="s in ['Open', 'Answered', 'Cancelled']" :key="s" :value="s">{{ t(`surveys.item.${s}`) }}</option>
            </select>
          </div>
          <HTable :is-empty="results.entries.length === 0 && !busy">
            <template #head>
              <tr>
                <th>{{ t("tasks.factSheet") }}</th>
                <th>{{ t("tasks.recipient") }}</th>
                <th v-for="q in results.questions" :key="q.id">{{ questionLabel(q) }}</th>
              </tr>
            </template>
            <tr v-for="e in results.entries" :key="e.id">
              <td>
                <RouterLink :to="`/inventory/${e.component.id}`" class="pc-name-link">{{ e.component.name }}</RouterLink>
                <div><HTag :label="t(`surveys.item.${e.status}`)" :color="e.status === 'Answered' ? 'success' : 'neutral'" /></div>
              </td>
              <td>
                <template v-if="e.answered_by">{{ e.answered_by.name }}</template>
                <template v-else>
                  <div v-for="a in e.assignees" :key="a.id">
                    {{ a.name }}
                    <small v-if="a.forwarded_by" class="pc-muted">
                      {{ t("surveys.forwardedBy", { name: a.forwarded_by.name }) }}{{ a.note ? `: ${a.note}` : "" }}
                    </small>
                  </div>
                </template>
              </td>
              <td v-for="q in results.questions" :key="q.id">
                <template v-if="e.answers[q.id]">
                  <span v-if="e.answers[q.id].unknown_reason" class="pc-muted">
                    {{ t("surveys.unknown") }}: {{ e.answers[q.id].unknown_reason }}
                  </span>
                  <template v-else>{{ shown(e.answers[q.id].text, q.id) }}</template>
                  <div v-if="q.kind === 'field' && e.answers[q.id].state && !e.answers[q.id].unknown_reason">
                    <small class="pc-muted">{{ t(`surveys.state.${e.answers[q.id].state}`) }}</small>
                  </div>
                </template>
                <template v-else>—</template>
              </td>
            </tr>
          </HTable>
          <div v-if="results.entries.length < results.total">
            <HButton
              :label="t('inventory.loadMoreChildren', { loaded: results.entries.length, total: results.total })"
              variant="secondary"
              size="sm"
              :loading="busy"
              @click="run((token) => load(token, true))"
            />
          </div>
        </div>
      </HTab>
    </HTabs>
  </div>
</template>

<style scoped lang="scss">
.results {
  &__top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
  }

  &__groups {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 19rem), 1fr));
    gap: 1rem;
    align-items: start;

    ul {
      display: grid;
      gap: 0.75rem;
      max-height: 26rem;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      font-size: 0.875rem;
      list-style: none;
    }

    li {
      display: grid;
      gap: 0.25rem;
    }
  }

  &__values li {
    grid-template-columns: minmax(0, 1fr) 5rem auto;
    align-items: center;
    overflow-wrap: anywhere;
  }

  &__bar {
    height: 0.4rem;
    overflow: hidden;
    border-radius: 999px;
    background: var(--surface-2);

    i {
      display: block;
      height: 100%;
      background: var(--accent);
    }
  }
}
</style>
