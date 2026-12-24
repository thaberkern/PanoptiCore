<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";
import { type SurveyDTO, surveysApi } from "@/api/tasks";
import { iconCopy } from "@/assets/icons";
import ProgressBar from "@/components/surveys/ProgressBar.vue";
import { HButton, HIconButton, HTable, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { formatDate } from "@/utils/format";

const { t, locale } = useI18n();
const router = useRouter();
const { busy, error, run } = useAction();
const items = ref<SurveyDTO[]>([]);
const total = ref(0);

function load(more = false) {
  return run(async (token) => {
    const page = await surveysApi.list(token, more ? items.value.length : 0);
    items.value = more ? [...items.value, ...page.items] : page.items;
    total.value = page.total;
  });
}
onMounted(() => load());

const linkOf = (s: SurveyDTO) => (s.status === "Draft" ? `/surveys/${s.id}/edit` : `/surveys/${s.id}`);

function create(source?: SurveyDTO) {
  return run(async (token) => {
    let input = { title: t("surveys.untitled") };
    if (source) {
      const { introduction, filter, recipient_rule, questions } = await surveysApi.get(token, source.id);
      input = Object.assign({ introduction, filter, recipient_rule, questions }, { title: t("surveys.copyOf", { name: source.title }) });
    }
    const created = await surveysApi.create(token, input);
    await router.push(`/surveys/${created.id}/edit`);
  });
}
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <span class="pc-toolbar__spacer" />
      <HButton :label="t('surveys.new')" :disabled="busy" @click="create()" />
    </div>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <HTable :is-empty="items.length === 0 && !busy">
      <template #head>
        <tr>
          <th>{{ t("surveys.name") }}</th>
          <th>{{ t("admin.colStatus") }}</th>
          <th>{{ t("surveys.dueOn") }}</th>
          <th>{{ t("surveys.progress") }}</th>
          <th>{{ t("tasks.creator") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="s in items" :key="s.id">
        <td><RouterLink :to="linkOf(s)" class="pc-name-link">{{ s.title }}</RouterLink></td>
        <td><HTag :label="t(`surveys.status.${s.status}`)" :color="s.status === 'Running' ? 'success' : 'neutral'" /></td>
        <td>{{ s.due_on ? formatDate(s.due_on, locale) : "—" }}</td>
        <td><ProgressBar v-if="s.status !== 'Draft'" :progress="s.progress" /><template v-else>—</template></td>
        <td>{{ s.creator?.name ?? "—" }}</td>
        <td>
          <div class="pc-row-actions"><HIconButton :icon="iconCopy" :label="t('surveys.copy')" @click="create(s)" /></div>
        </td>
      </tr>
      <template #empty>
        <div class="pc-empty">
          <p class="pc-empty__title">{{ t("surveys.empty") }}</p>
          <p class="pc-empty__text">{{ t("surveys.emptyText") }}</p>
        </div>
      </template>
    </HTable>
    <div v-if="items.length < total">
      <HButton
        :label="t('inventory.loadMoreChildren', { loaded: items.length, total })"
        variant="secondary"
        size="sm"
        :loading="busy"
        @click="load(true)"
      />
    </div>
  </div>
</template>
