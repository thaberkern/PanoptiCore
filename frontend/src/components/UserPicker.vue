<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { apiClient, type UserSummaryDTO } from "@/api/client";
import SearchPicker from "@/components/SearchPicker.vue";

/** Search field for one active user. */
defineProps<{ label: string; name?: string; required?: boolean; hideLabel?: boolean }>();
const model = defineModel<string>({ required: true });
const emit = defineEmits<{ picked: [user: UserSummaryDTO | null] }>();

const { t } = useI18n();
let users: UserSummaryDTO[] = [];

async function search(token: string, query: string) {
  users = (await apiClient.listUsers(token, query, 20)).items;
  return users.map((user) => ({ id: user.id, name: user.display_name, hint: user.email }));
}
</script>

<template>
  <SearchPicker
    v-model="model"
    :label="label"
    :name="name"
    :placeholder="t('tasks.pickUser')"
    :empty-text="t('tasks.noUser')"
    :required="required"
    :hide-label="hideLabel"
    :search="search"
    @picked="(id) => emit('picked', users.find((user) => user.id === id) ?? null)"
  />
</template>
