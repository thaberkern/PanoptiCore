<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { apiClient } from "@/api/client";
import type { AssetDTO } from "@/api/roadmap";
import SearchPicker from "@/components/SearchPicker.vue";

/** Search field for one Fact Sheet. `extra` offers assets that exist only in a scenario. */
const props = defineProps<{ label: string; types: string[]; name?: string; required?: boolean; exclude?: string[]; extra?: AssetDTO[] }>();
const model = defineModel<string>({ required: true });
const emit = defineEmits<{ picked: [asset: AssetDTO | null] }>();

const { t } = useI18n();
let assets: AssetDTO[] = [];

async function search(token: string, query: string) {
  const pages = await Promise.all(props.types.map((type) => apiClient.listComponents(token, { q: query, type, limit: 20, sort_by: "name" })));
  const wanted = query.trim().toLowerCase();
  assets = [
    ...(props.extra ?? []).filter((a) => props.types.includes(a.type) && a.name.toLowerCase().includes(wanted)),
    ...pages.flatMap((page) => page.items),
  ].filter((a) => !props.exclude?.includes(a.id));
  return assets.slice(0, 30).map((a) => ({ id: a.id, name: a.name, hint: a.type }));
}
</script>

<template>
  <SearchPicker
    v-model="model"
    :label="label"
    :name="name"
    :placeholder="t('roadmap.pickAsset')"
    :empty-text="t('roadmap.noAsset')"
    :required="required"
    :search="search"
    @picked="(id) => emit('picked', assets.find((a) => a.id === id) ?? null)"
  />
</template>
