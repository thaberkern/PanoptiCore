<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { apiClient, type ElementTypeDTO } from "@/api/client";
import type { InitiativeDTO } from "@/api/roadmap";
import { HButton, HInput } from "@/components/ui";
import UserPicker from "@/components/UserPicker.vue";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";
import { INITIATIVE_STATUS } from "@/utils/roadmap";

const props = defineProps<{ initiatives: InitiativeDTO[] }>();
const emit = defineEmits<{ close: []; created: [id: string] }>();

const { t } = useI18n();
const { busy, error, run } = useAction();
const elementTypes = ref<ElementTypeDTO[]>([]);
const elementTypeId = ref("");
const name = ref("");
const description = ref("");
const status = ref("Planned");
const start = ref("");
const end = ref("");
const owner = ref("");
const parentId = ref("");

onMounted(() =>
  run(async (token) => {
    elementTypes.value = (await apiClient.getMetaModel(token)).element_types.filter((et) => et.meta_type_key === "Initiative");
    elementTypeId.value = (elementTypes.value.find((et) => et.key === "project") ?? elementTypes.value[0])?.id ?? "";
  }),
);
const isProgram = computed(() => elementTypes.value.find((et) => et.id === elementTypeId.value)?.key === "program");

async function save() {
  let id = "";
  const ok = await run(async (token) => {
    const created = await apiClient.createComponent(token, {
      type: "Initiative",
      element_type_id: elementTypeId.value || undefined,
      parent_id: (!isProgram.value && parentId.value) || undefined,
      name: name.value.trim(),
      description: description.value.trim(),
      lifecycle_phase: "Active",
      owner_user_id: owner.value || null,
      attributes: {
        initiative_status: status.value,
        ...(start.value && { initiative_start: start.value }),
        ...(end.value && { initiative_end: end.value }),
      },
    });
    id = created.id;
  });
  if (ok) emit("created", id);
}
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('close')">
    <form v-modal-escape="() => emit('close')" class="pc-modal" role="dialog" aria-modal="true" aria-labelledby="initiative-title" @submit.prevent="save">
      <div class="pc-modal__head">
        <h2 id="initiative-title" class="pc-modal__title">{{ t("roadmap.newInitiative") }}</h2>
      </div>
      <HInput v-model="name" :label="t('roadmap.name')" maxlength="200" required />
      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("roadmap.type") }}</span>
          <select v-model="elementTypeId">
            <option v-for="et in elementTypes" :key="et.id" :value="et.id">{{ et.label }}</option>
          </select>
        </label>
        <label class="pc-field">
          <span>{{ t("roadmap.status") }}</span>
          <select v-model="status">
            <option v-for="s in INITIATIVE_STATUS" :key="s" :value="s">{{ t(`roadmap.statusValue.${s}`) }}</option>
          </select>
        </label>
      </div>
      <div class="pc-field-row">
        <HInput v-model="start" type="date" :label="t('roadmap.start')" />
        <HInput v-model="end" type="date" :label="t('roadmap.end')" :min="start" />
      </div>
      <UserPicker v-model="owner" :label="t('roadmap.owner')" />
      <label v-if="!isProgram && props.initiatives.length > 0" class="pc-field">
        <span>{{ t("roadmap.program") }}</span>
        <select v-model="parentId">
          <option value="">{{ t("roadmap.noProgram") }}</option>
          <option v-for="i in props.initiatives.filter((i) => !i.parent_id)" :key="i.id" :value="i.id">{{ i.name }}</option>
        </select>
      </label>
      <label class="pc-field">
        <span>{{ t("roadmap.description") }}</span>
        <textarea v-model="description" rows="3" maxlength="5000" />
      </label>
      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('close')" />
        <HButton :label="t('common.save')" type="submit" :loading="busy" />
      </div>
    </form>
  </div>
</template>
