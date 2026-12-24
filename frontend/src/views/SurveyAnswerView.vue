<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";
import { ApiError } from "@/api/client";
import { type FormItemDTO, type ResponseDTO, type SurveyFormDTO, surveysApi } from "@/api/tasks";
import PageHeader from "@/components/PageHeader.vue";
import QuestionField from "@/components/surveys/QuestionField.vue";
import { HButton, HInput, HTable, HTag } from "@/components/ui";
import UserPicker from "@/components/UserPicker.vue";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";
import { useAuthStore } from "@/stores/auth";
import { useTasksStore } from "@/stores/tasks";
import { formatDate } from "@/utils/format";
import { questionLabel } from "@/utils/tasks";

const TABLE_MAX_QUESTIONS = 10;

const { t, locale } = useI18n();
const route = useRoute();
const authStore = useAuthStore();
const tasksStore = useTasksStore();
const { busy, error, status, run } = useAction();

interface Input {
  value: unknown;
  unknown: boolean;
  reason: string;
  touched: boolean;
}
const surveyId = String(route.params.id);
const form = ref<SurveyFormDTO | null>(null);
/** Answers being edited by entry and question. */
const inputs = reactive<Record<string, Record<string, Input>>>({});
const seals = ref<string[]>([]);
const mode = ref<"list" | "table">("list");
const forwarding = ref<FormItemDTO | null>(null);
const forwardTo = ref("");
const forwardName = ref("");
const forwardNote = ref("");
const timers = new Map<string, ReturnType<typeof setTimeout>>();

const questions = computed(() => form.value?.questions.filter((q) => !q.missing) ?? []);
const canUseTable = computed(() => questions.value.length <= TABLE_MAX_QUESTIONS && (form.value?.total ?? 0) > 1);
const isLocked = (item: FormItemDTO) => form.value?.status !== "Running" || item.status === "Cancelled" || (item.status === "Answered" && !item.answered_by_me);

/** Edited answers win over the draft, the submitted answer and the Fact Sheet. */
function prepare(item: FormItemDTO) {
  const previous = inputs[item.id] ?? {};
  inputs[item.id] = Object.fromEntries(
    questions.value
      .filter((q) => q.id in item.current)
      .map((q) => {
        if (previous[q.id]?.touched) return [q.id, previous[q.id]];
        const saved = item.draft[q.id] ?? item.answers[q.id];
        return [
          q.id,
          {
            value: saved ? saved.value : item.current[q.id],
            unknown: Boolean(saved?.unknown_reason),
            reason: saved?.unknown_reason ?? "",
            touched: q.id in item.draft,
          },
        ];
      }),
  );
}

async function load(token: string, more = false) {
  const next = await surveysApi.form(token, surveyId, more ? form.value?.items.length : 0);
  form.value = more && form.value ? { ...next, items: [...form.value.items, ...next.items] } : next;
  for (const item of next.items) prepare(item);
}
onMounted(() => run((token) => load(token)));

function responses(item: FormItemDTO, onlyTouched = false): Record<string, ResponseDTO> {
  return Object.fromEntries(
    Object.entries(inputs[item.id])
      .filter(([, input]) => input.touched || !onlyTouched)
      .map(([id, input]) => [
        id,
        { value: input.unknown ? null : input.value, unknown_reason: input.unknown ? input.reason : "", seen: item.current[id] },
      ]),
  );
}

function saveDraft(item: FormItemDTO) {
  timers.delete(item.id);
  // A draft is a safety net. If it fails, submitting shows the reason.
  if (authStore.accessToken) surveysApi.saveDraft(authStore.accessToken, item.id, responses(item, true)).catch(() => {});
}
function change(item: FormItemDTO, questionId: string, next: Partial<Input>) {
  Object.assign(inputs[item.id][questionId], next, { touched: true });
  clearTimeout(timers.get(item.id));
  timers.set(item.id, setTimeout(() => saveDraft(item), 800));
}
onBeforeUnmount(() => {
  for (const [id, timer] of timers) {
    clearTimeout(timer);
    const item = form.value?.items.find((i) => i.id === id);
    if (item) saveDraft(item);
  }
});

/** Reads one page again and keeps what was entered. */
async function refresh(token: string) {
  const loaded = form.value?.items.length ?? 0;
  await load(token);
  while (form.value && form.value.items.length < Math.min(loaded, form.value.total)) await load(token, true);
}

function submit(item: FormItemDTO) {
  clearTimeout(timers.get(item.id));
  timers.delete(item.id);
  return run(
    async (token) => {
      try {
        await surveysApi.submit(token, item.id, responses(item), seals.value.includes(item.id));
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) await refresh(token);
        throw err;
      }
      delete inputs[item.id];
      await refresh(token);
      void tasksStore.refresh();
    },
    t("surveys.submitted", { name: item.component.name }),
  );
}

function startForward(item: FormItemDTO) {
  forwarding.value = item;
  forwardTo.value = "";
  forwardNote.value = "";
}
async function forward() {
  const item = forwarding.value;
  if (!item) return;
  const ok = await run(async (token) => {
    await surveysApi.forward(token, item.id, forwardTo.value, forwardNote.value);
    forwarding.value = null;
    void tasksStore.refresh();
    if (form.value?.total === 1) form.value = { ...form.value, items: [], total: 0, open: 0 };
    else await load(token);
  }, t("surveys.forwarded", { name: forwardName.value }));
  if (!ok && forwarding.value === null) error.value = "";
}
</script>

<template>
  <div class="pc-page">
    <PageHeader :title="form?.title ?? t('surveys.title')">
      <template #crumbs><RouterLink to="/tasks">{{ t("tasks.title") }}</RouterLink></template>
      <template v-if="form" #meta>
        <HTag :label="t('surveys.due', { date: formatDate(form.due_on, locale) })" />
        <HTag v-if="form.status === 'Running'" :label="t('surveys.openEntries', { count: form.open }, form.open)" :color="form.open ? 'warning' : 'success'" />
        <span v-if="form.creator" class="pc-muted">{{ t("surveys.by", { name: form.creator.name }) }}</span>
      </template>
    </PageHeader>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">
      {{ status }} <template v-if="form?.open === 0">{{ t("surveys.allDone") }}</template>
    </p>
    <p v-if="error && !forwarding" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <template v-if="form">
      <p v-if="form.status !== 'Running'" class="pc-alert pc-alert--warn">{{ t("surveys.ended") }}</p>
      <p v-if="form.introduction" class="answer__intro">{{ form.introduction }}</p>
      <p class="pc-hint">{{ t("surveys.visibility") }} <template v-if="!authStore.canEdit">{{ t("surveys.viewerHint") }}</template></p>
      <div v-if="canUseTable" class="pc-seg answer__mode" role="group" :aria-label="t('surveys.title')">
        <button type="button" class="pc-seg__btn" :aria-pressed="mode === 'list'" @click="mode = 'list'">{{ t("surveys.viewList") }}</button>
        <button type="button" class="pc-seg__btn" :aria-pressed="mode === 'table'" @click="mode = 'table'">{{ t("surveys.viewTable") }}</button>
      </div>

      <HTable v-if="mode === 'table'" class="answer__table">
        <template #head>
          <tr>
            <th>{{ t("tasks.factSheet") }}</th>
            <th v-for="q in questions" :key="q.id">{{ questionLabel(q) }}{{ q.required ? " *" : "" }}</th>
            <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
          </tr>
        </template>
        <tr v-for="item in form.items" :key="item.id">
          <td>
            <RouterLink :to="`/inventory/${item.component.id}`" class="pc-name-link">{{ item.component.name }}</RouterLink>
            <div><HTag :label="t(`surveys.item.${item.status}`)" :color="item.status === 'Answered' ? 'success' : 'neutral'" /></div>
          </td>
          <td v-for="q in questions" :key="q.id">
            <QuestionField
              v-if="inputs[item.id]?.[q.id]"
              :question="q"
              :current="item.current[q.id]"
              :current-text="item.current_text[q.id]"
              :value="inputs[item.id][q.id].value"
              :unknown="inputs[item.id][q.id].unknown"
              :reason="inputs[item.id][q.id].reason"
              :disabled="isLocked(item)"
              compact
              @update:value="change(item, q.id, { value: $event })"
              @update:unknown="change(item, q.id, { unknown: $event })"
              @update:reason="change(item, q.id, { reason: $event })"
            />
            <template v-else>{{ t("surveys.notApplicable") }}</template>
          </td>
          <td>
            <HButton
              v-if="!isLocked(item)"
              :label="t(item.status === 'Answered' ? 'surveys.correct' : 'surveys.submit')"
              size="sm"
              :variant="item.status === 'Answered' ? 'secondary' : 'primary'"
              :disabled="busy"
              @click="submit(item)"
            />
          </td>
        </tr>
      </HTable>

      <template v-else>
        <form v-for="item in form.items" :key="item.id" class="pc-section" @submit.prevent="submit(item)">
          <div class="pc-section__head">
            <h2 class="pc-section__title">
              <RouterLink :to="`/inventory/${item.component.id}`" class="pc-name-link">{{ item.component.name }}</RouterLink>
              <span class="pc-muted answer__type">{{ item.component.type }}</span>
            </h2>
            <HTag :label="t(`surveys.item.${item.status}`)" :color="item.status === 'Answered' ? 'success' : 'neutral'" />
          </div>
          <p v-if="item.forwarded_by" class="pc-hint">
            {{ t("surveys.forwardedBy", { name: item.forwarded_by.name }) }}<template v-if="item.note">: {{ item.note }}</template>
          </p>
          <p v-if="item.status === 'Answered' && !item.answered_by_me" class="pc-hint">
            {{ t("surveys.answeredBy", { name: item.answered_by?.name ?? "—" }) }}
          </p>
          <template v-else>
            <div class="answer__questions">
              <template v-for="q in questions" :key="q.id">
                <QuestionField
                  v-if="inputs[item.id]?.[q.id]"
                  :question="q"
                  :current="item.current[q.id]"
                  :current-text="item.current_text[q.id]"
                  :value="inputs[item.id][q.id].value"
                  :unknown="inputs[item.id][q.id].unknown"
                  :reason="inputs[item.id][q.id].reason"
                  :disabled="isLocked(item)"
                  @update:value="change(item, q.id, { value: $event })"
                  @update:unknown="change(item, q.id, { unknown: $event })"
                  @update:reason="change(item, q.id, { reason: $event })"
                />
              </template>
            </div>
            <div v-if="!isLocked(item)" class="answer__actions">
              <label v-if="item.can_confirm_seal" class="pc-check">
                <input v-model="seals" type="checkbox" :value="item.id" />
                <span>{{ t("surveys.confirmSeal") }}</span>
              </label>
              <HButton v-if="item.status === 'Open'" :label="t('surveys.forward')" variant="ghost" :disabled="busy" @click="startForward(item)" />
              <HButton
                :label="t(item.status === 'Answered' ? 'surveys.correct' : 'surveys.submit')"
                :variant="item.status === 'Answered' ? 'secondary' : 'primary'"
                type="submit"
                :disabled="busy"
              />
            </div>
          </template>
        </form>
      </template>
      <div v-if="form.items.length < form.total">
        <HButton
          :label="t('inventory.loadMoreChildren', { loaded: form.items.length, total: form.total })"
          variant="secondary"
          size="sm"
          :loading="busy"
          @click="run((token) => load(token, true))"
        />
      </div>
    </template>

    <div v-if="forwarding" class="pc-modal-backdrop" @click.self="forwarding = null">
      <form
        v-modal-escape="() => (forwarding = null)"
        class="pc-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="forward-title"
        @submit.prevent="forward"
      >
        <div class="pc-modal__head">
          <h2 id="forward-title" class="pc-modal__title">{{ t("surveys.forwardTitle", { name: forwarding.component.name }) }}</h2>
        </div>
        <UserPicker v-model="forwardTo" :label="t('surveys.forwardTo')" required @picked="forwardName = $event?.display_name ?? ''" />
        <HInput v-model="forwardNote" :label="t('surveys.forwardNote')" maxlength="2000" />
        <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
        <div class="pc-form-actions">
          <HButton :label="t('common.cancel')" variant="secondary" @click="forwarding = null" />
          <HButton :label="t('surveys.forward')" type="submit" :disabled="!forwardTo" :loading="busy" />
        </div>
      </form>
    </div>
  </div>
</template>

<style scoped lang="scss">
.answer {
  &__intro {
    max-width: 70ch;
    margin: 0;
    white-space: pre-line;
  }

  &__mode {
    justify-self: start;
    align-self: flex-start;
  }

  &__type {
    margin-left: 0.5rem;
    font-size: 0.8rem;
    font-weight: 400;
  }

  &__questions {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr));
    gap: 1rem;
  }

  &__actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 0.6rem;

    .pc-check {
      margin-right: auto;
    }
  }

  &__table :deep(td) {
    min-width: 11rem;
    vertical-align: top;
  }
}
</style>
