<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";
import {
  type AdvancedFilterDTO,
  apiClient,
  type AttributeDefinitionDTO,
  type ElementTypeDTO,
  type MetaType,
} from "@/api/client";
import { type QuestionInput, type RecipientSource, type SurveyDTO, type SurveyPreviewDTO, surveysApi } from "@/api/tasks";
import { iconArrowDown, iconArrowUp } from "@/assets/icons";
import AdvancedFilterBar from "@/components/AdvancedFilterBar.vue";
import PageHeader from "@/components/PageHeader.vue";
import QuestionField from "@/components/surveys/QuestionField.vue";
import QuestionsEditor from "@/components/surveys/QuestionsEditor.vue";
import { HButton, HIconButton, HInput, HTable } from "@/components/ui";
import UserPicker from "@/components/UserPicker.vue";
import { confirmDelete } from "@/composables/confirmDelete";
import { useAction } from "@/composables/useAction";
import { confirmDialog } from "@/composables/useConfirm";
import { useUnsavedChanges } from "@/composables/useUnsavedChanges";

const STEPS = ["basics", "selection", "recipients", "questions"] as const;
const SOURCES: RecipientSource[] = ["owner", "responsible", "accountable", "team_lead"];

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const { busy, error, status, run } = useAction();

const id = String(route.params.id);
const survey = ref<SurveyDTO | null>(null);
const preview = ref<SurveyPreviewDTO | null>(null);
const definitions = ref<AttributeDefinitionDTO[]>([]);
const metaTypes = ref<MetaType[]>([]);
const elementTypes = ref<ElementTypeDTO[]>([]);
const step = ref<(typeof STEPS)[number]>("basics");
const names = reactive<Record<string, string>>({});
const showPreview = ref(false);

const form = reactive({
  title: "",
  introduction: "",
  due_on: "",
  query: "",
  filter: { combinator: "AND", rules: [] } as AdvancedFilterDTO,
  sources: [] as RecipientSource[],
  all: false,
  manual: {} as Record<string, string>,
  questions: [] as QuestionInput[],
});
const saved = ref("");
const isDirty = computed(() => survey.value?.status === "Draft" && saved.value !== JSON.stringify(form));
useUnsavedChanges(isDirty);

const orderedSources = computed(() => [...form.sources, ...SOURCES.filter((s) => !form.sources.includes(s))]);
const index = computed(() => STEPS.indexOf(step.value));
const previewQuestions = computed(() =>
  form.questions.map((q, i) => ({
    ...q,
    id: String(i),
    missing: false,
    attribute: definitions.value.find((d) => `attr:${d.key}` === q.field_key) ?? null,
  })),
);

function apply(next: SurveyDTO) {
  survey.value = next;
  Object.assign(form, {
    title: next.title,
    introduction: next.introduction,
    due_on: next.due_on,
    query: next.filter.query,
    filter: { combinator: next.filter.filter.combinator || "AND", rules: next.filter.filter.rules ?? [] },
    sources: next.recipient_rule.sources ?? [],
    all: next.recipient_rule.all,
    manual: next.recipient_rule.manual ?? {},
    questions: next.questions.map(({ kind, field_key, label, answer_type, options, required }) => ({
      kind,
      field_key,
      label,
      answer_type,
      options: options ?? [],
      required,
    })),
  });
  saved.value = JSON.stringify(form);
}

async function save(token: string) {
  if (!survey.value) return;
  if (isDirty.value) {
    apply(
      await surveysApi.update(token, id, {
        title: form.title,
        introduction: form.introduction,
        due_on: form.due_on,
        filter: { query: form.query, filter: form.filter },
        recipient_rule: { sources: form.sources, all: form.all, manual: form.manual },
        questions: form.questions,
        version: survey.value.version,
      }),
    );
  }
  preview.value = await surveysApi.preview(token, id);
}

onMounted(() =>
  run(async (token) => {
    const [loaded, model] = await Promise.all([surveysApi.get(token, id), apiClient.getMetaModel(token)]);
    if (loaded.status !== "Draft") {
      await router.replace(`/surveys/${id}`);
      return;
    }
    metaTypes.value = model.types;
    definitions.value = model.attributes;
    elementTypes.value = model.element_types;
    apply(loaded);
    preview.value = await surveysApi.preview(token, id);
  }),
);

/** Every change of the step saves the draft. */
async function go(next: (typeof STEPS)[number]) {
  if (await run(save)) step.value = next;
}

function toggleSource(source: RecipientSource) {
  form.sources = form.sources.includes(source) ? form.sources.filter((s) => s !== source) : [...form.sources, source];
}
function moveSource(source: RecipientSource, by: number) {
  const next = [...form.sources];
  const at = next.indexOf(source);
  next.splice(at + by, 0, ...next.splice(at, 1));
  form.sources = next;
}
/** People named by hand stay in the list until the next save. */
const byHand = computed(() => Object.keys(form.manual).filter((c) => !preview.value?.without_recipient.some((a) => a.id === c)));
function setManual(componentId: string, userId: string) {
  const next = { ...form.manual };
  if (userId) next[componentId] = userId;
  else delete next[componentId];
  form.manual = next;
}

async function start() {
  if (!(await run(save)) || !preview.value || !survey.value) return;
  const count = preview.value.recipients;
  const ok = await confirmDialog({
    title: t("surveys.startTitle"),
    message: t("surveys.startText", { recipients: t("surveys.recipients", { count }, count) }),
    confirmLabel: t("surveys.start"),
  });
  if (!ok) return;
  const version = survey.value.version;
  await run(async (token) => {
    survey.value = await surveysApi.start(token, id, version);
    await router.push(`/surveys/${id}`);
  });
}

async function discard() {
  if (!(await confirmDelete(survey.value?.title))) return;
  await run(async (token) => {
    await surveysApi.remove(token, id);
    survey.value = null;
    await router.push({ path: "/tasks", query: { tab: "surveys" } });
  });
}
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="form.title || t('surveys.new')">
      <template #crumbs>
        <RouterLink :to="{ path: '/tasks', query: { tab: 'surveys' } }">{{ t("surveys.title") }}</RouterLink>
      </template>
      <template v-if="survey" #actions>
        <HButton :label="t('surveys.discard')" variant="ghost" :disabled="busy" @click="discard" />
        <HButton :label="t('common.save')" variant="secondary" :disabled="!isDirty" :loading="busy" @click="run(save, t('surveys.draftSaved'))" />
      </template>
    </PageHeader>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>

    <template v-if="survey">
      <nav :aria-label="t('surveys.title')">
        <ol class="steps">
          <li v-for="(s, i) in STEPS" :key="s">
            <button type="button" class="steps__item" :aria-current="step === s ? 'step' : undefined" :disabled="busy" @click="go(s)">
              <span class="steps__number" aria-hidden="true">{{ i + 1 }}</span>{{ t(`surveys.steps.${s}`) }}
            </button>
          </li>
        </ol>
      </nav>

      <section v-if="step === 'basics'" class="pc-section">
        <HInput v-model="form.title" :label="t('surveys.name')" maxlength="200" required />
        <label class="pc-field">
          <span>{{ t("surveys.introduction") }}</span>
          <textarea v-model="form.introduction" rows="4" maxlength="5000" />
          <small class="pc-hint">{{ t("surveys.introductionHint") }}</small>
        </label>
        <HInput v-model="form.due_on" type="date" :label="t('surveys.dueOn')" class="steps__date" />
      </section>

      <section v-else-if="step === 'selection'" class="pc-section">
        <AdvancedFilterBar
          v-model="form.filter"
          scope="inventory"
          :meta-types="metaTypes"
          :element-types="elementTypes"
          :attribute-defs="definitions"
          @apply="run(save)"
        >
          <template #leading>
            <form class="pc-search" @submit.prevent="run(save)">
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <circle cx="11" cy="11" r="8" />
                <line x1="21" y1="21" x2="16.65" y2="16.65" stroke-linecap="round" />
              </svg>
              <input v-model="form.query" type="search" :placeholder="t('inventory.searchPlaceholder')" :aria-label="t('nav.search')" @change="run(save)" />
            </form>
          </template>
        </AdvancedFilterBar>
        <p v-if="preview" role="status">
          <strong>{{ t("surveys.matching", { count: preview.fact_sheets }, preview.fact_sheets) }}</strong>
        </p>
        <p class="pc-hint">{{ t("surveys.selectionLimit") }}</p>
      </section>

      <section v-else-if="step === 'recipients'" class="pc-section">
        <h2 class="pc-section__title">{{ t("surveys.askWhom") }}</h2>
        <ol class="sources">
          <li v-for="s in orderedSources" :key="s">
            <label class="pc-check">
              <input type="checkbox" :checked="form.sources.includes(s)" @change="toggleSource(s)" />
              <span>{{ t(`surveys.source.${s}`) }}</span>
            </label>
            <div v-if="form.sources.includes(s) && !form.all && form.sources.length > 1" class="pc-row-actions">
              <HIconButton :icon="iconArrowUp" :label="t('surveys.moveUp')" :disabled="form.sources[0] === s" @click="moveSource(s, -1)" />
              <HIconButton
                :icon="iconArrowDown"
                :label="t('surveys.moveDown')"
                :disabled="form.sources[form.sources.length - 1] === s"
                @click="moveSource(s, 1)"
              />
            </div>
          </li>
        </ol>
        <label class="pc-check"><input v-model="form.all" type="radio" :value="false" /><span>{{ t("surveys.ruleFirst") }}</span></label>
        <label class="pc-check"><input v-model="form.all" type="radio" :value="true" /><span>{{ t("surveys.ruleAll") }}</span></label>
        <div>
          <HButton :label="t('common.save')" variant="secondary" size="sm" :disabled="!isDirty" :loading="busy" @click="run(save)" />
        </div>
        <template v-if="preview && !isDirty && preview.without_recipient.length === 0">
          <p class="pc-hint">{{ t("surveys.allHaveRecipient") }}</p>
        </template>
        <template v-if="preview && preview.without_recipient.length > 0">
          <h3 class="pc-section__title">
            {{ t("surveys.withoutRecipient", { count: preview.without_recipient.length }, preview.without_recipient.length) }}
          </h3>
          <p class="pc-hint">{{ t("surveys.withoutHint") }}</p>
          <HTable>
            <template #head>
              <tr>
                <th>{{ t("tasks.factSheet") }}</th>
                <th>{{ t("tasks.recipient") }}</th>
              </tr>
            </template>
            <tr v-for="asset in preview.without_recipient.slice(0, 100)" :key="asset.id">
              <td>{{ asset.name }} <span class="pc-muted">{{ asset.type }}</span></td>
              <td>
                <UserPicker
                  :model-value="form.manual[asset.id] ?? ''"
                  :label="asset.name"
                  :name="names[asset.id]"
                  hide-label
                  @update:model-value="setManual(asset.id, $event)"
                  @picked="names[asset.id] = $event?.display_name ?? ''"
                />
              </td>
            </tr>
          </HTable>
        </template>
        <p v-if="byHand.length > 0" class="pc-hint">
          {{ t("surveys.namedByHand", { count: byHand.length }, byHand.length) }}
          <button type="button" class="steps__link" @click="form.manual = {}">{{ t("surveys.resetManual") }}</button>
        </p>
      </section>

      <template v-else>
        <QuestionsEditor v-model="form.questions" :fields="preview?.fields ?? []" />
        <section class="pc-section">
          <div class="pc-section__head">
            <h2 class="pc-section__title">{{ t("surveys.steps.review") }}</h2>
            <HButton :label="t('surveys.previewForm')" variant="secondary" size="sm" :aria-expanded="showPreview" @click="showPreview = !showPreview" />
          </div>
          <div v-if="showPreview" class="preview">
            <h3>{{ form.title }}</h3>
            <p v-if="form.introduction">{{ form.introduction }}</p>
            <QuestionField
              v-for="q in previewQuestions"
              :key="q.id"
              :question="q"
              :current="null"
              :value="null"
              :unknown="false"
              reason=""
            />
          </div>
          <p v-if="preview">
            {{ t("surveys.matching", { count: preview.fact_sheets }, preview.fact_sheets) }} ·
            {{ t("surveys.recipients", { count: preview.recipients }, preview.recipients) }}
            <template v-if="preview.without_recipient.length > 0">
              · {{ t("surveys.leaveOut") }}: {{ preview.without_recipient.length }}
            </template>
          </p>
          <p v-if="preview && !preview.mail_enabled" class="pc-alert pc-alert--warn">{{ t("surveys.noMail") }}</p>
        </section>
      </template>

      <div class="pc-form-actions">
        <HButton v-if="index > 0" :label="t('surveys.back')" variant="secondary" :disabled="busy" @click="go(STEPS[index - 1])" />
        <HButton v-if="index < STEPS.length - 1" :label="t('surveys.next')" :loading="busy" @click="go(STEPS[index + 1])" />
        <HButton v-else :label="t('surveys.start')" :loading="busy" :disabled="form.questions.length === 0" @click="start" />
      </div>
    </template>
  </div>
</template>

<style scoped lang="scss">
.steps {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin: 0;
  padding: 0;
  list-style: none;

  &__item {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--pc-control-h);
    padding: 0.2rem 0.9rem 0.2rem 0.4rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
    font: inherit;
    font-size: 0.85rem;
    cursor: pointer;

    &[aria-current] {
      border-color: var(--accent);
      background: var(--accent-soft);
      color: var(--accent-text);
      font-weight: 600;
    }
  }

  &__number {
    display: grid;
    width: 1.6rem;
    height: 1.6rem;
    border-radius: 999px;
    background: var(--surface-2);
    font-size: 0.75rem;
    place-items: center;
  }

  &__date {
    max-width: 14rem;
  }

  &__link {
    border: none;
    background: none;
    color: var(--accent-text);
    font: inherit;
    cursor: pointer;
  }
}

.sources {
  display: grid;
  gap: 0.35rem;
  max-width: 28rem;
  margin: 0;
  padding: 0;
  list-style: none;

  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 2.2rem;
  }
}

.preview {
  display: grid;
  gap: 1rem;
  padding: 1rem;
  border: 1px dashed var(--border-strong);
  border-radius: var(--pc-radius);

  h3,
  p {
    margin: 0;
    white-space: pre-line;
  }
}
</style>
