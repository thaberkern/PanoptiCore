<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { type EmailsDTO, tasksApi } from "@/api/tasks";
import { HButton, HTable, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { formatDate } from "@/utils/format";

const { t, locale } = useI18n();
const { busy, error, run } = useAction();
const emails = ref<EmailsDTO | null>(null);
onMounted(() => run(async (token) => (emails.value = await tasksApi.emails(token))));
</script>

<template>
  <div class="pc-page">
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <template v-if="emails">
      <p v-if="!emails.mail_enabled" class="pc-alert pc-alert--warn">{{ t("tasks.emailsDisabled") }}</p>
      <p v-else-if="emails.items.length === 0" class="pc-alert pc-alert--ok">{{ t("tasks.emailsOk") }}</p>
      <template v-if="emails.items.length > 0">
        <div class="pc-toolbar">
          <span class="pc-hint">{{ t("tasks.emailsFailed") }}</span>
          <span class="pc-toolbar__spacer" />
          <HButton
            :label="t('tasks.retry')"
            :loading="busy"
            :disabled="!emails.mail_enabled"
            @click="run(async (token) => (emails = await tasksApi.retryEmails(token)))"
          />
        </div>
        <HTable>
          <template #head>
            <tr>
              <th>{{ t("tasks.recipient") }}</th>
              <th>{{ t("detail.createdAt") }}</th>
              <th>{{ t("tasks.attempts") }}</th>
              <th>{{ t("tasks.error") }}</th>
            </tr>
          </template>
          <tr v-for="mail in emails.items" :key="mail.id">
            <td>{{ mail.user?.name ?? "—" }}</td>
            <td>{{ formatDate(mail.created_at, locale) }}</td>
            <td>{{ mail.attempts }} <HTag v-if="mail.given_up" :label="t('tasks.givenUp')" color="danger" /></td>
            <td class="pc-muted">{{ mail.last_error }}</td>
          </tr>
        </HTable>
      </template>
    </template>
  </div>
</template>
