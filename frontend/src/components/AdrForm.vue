<script setup lang="ts">
/**
 * Shared ADR create/edit form (SPEC-0017 / SPEC-0021), rendered inside a Harbor modal.
 * Used by the global ADR directory and by the ADR tab of a fact sheet.
 */
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { HButton } from "@/components/ui";
import { useModal } from "@/composables/useModal";
import type { ADRStatus, ADRTypeDTO, ArchitectureDecisionDTO, ComponentDTO } from "@/api/client";

const props = defineProps<{
  types: ADRTypeDTO[];
  /** When set, the user picks the primary asset; otherwise `componentId` is used. */
  components?: ComponentDTO[];
  componentId?: string;
  initial?: ArchitectureDecisionDTO | null;
  defaultDeciders?: string;
  error?: string;
}>();

const emit = defineEmits<{
  submit: [payload: Partial<ArchitectureDecisionDTO>];
  cancel: [];
}>();

const { t } = useI18n();
const formRef = ref<HTMLElement | null>(null);
useModal(formRef, () => emit("cancel"));

const STATUSES: ADRStatus[] = ["Draft", "Proposed", "Accepted", "Deprecated", "Rejected"];

const formComponentId = ref("");
const formTypeId = ref("");
const formTitle = ref("");
const formStatus = ref<ADRStatus>("Proposed");
const formDecisionDate = ref("");
const formDeciders = ref("");
const formTagsCsv = ref("");
const formContext = ref("");
const formDecision = ref("");
const formExtraSections = ref<Record<string, string>>({});
const formCustomFields = ref<Record<string, unknown>>({});

const selectedType = computed(() => props.types.find((tp) => tp.id === formTypeId.value) ?? null);

function reset() {
  const adr = props.initial;
  formComponentId.value = adr?.component_id ?? props.componentId ?? props.components?.[0]?.id ?? "";
  formTypeId.value = adr?.adr_type_id ?? props.types[0]?.id ?? "";
  formTitle.value = adr?.title ?? "";
  formStatus.value = adr?.status ?? "Proposed";
  formDecisionDate.value = adr?.decision_date ?? "";
  formDeciders.value = adr?.deciders ?? props.defaultDeciders ?? "";
  formTagsCsv.value = (adr?.tags ?? []).join(", ");
  formContext.value = adr?.context ?? "";
  formDecision.value = adr?.decision ?? "";
  formExtraSections.value = { ...(adr?.extra_sections_data ?? {}) };
  formCustomFields.value = { ...(adr?.custom_fields_data ?? {}) };
}

watch(() => props.initial, reset, { immediate: true });

function submit() {
  emit("submit", {
    component_id: formComponentId.value,
    adr_type_id: formTypeId.value,
    title: formTitle.value.trim(),
    status: formStatus.value,
    decision_date: formDecisionDate.value.trim() || null,
    deciders: formDeciders.value.trim(),
    context: formContext.value,
    decision: formDecision.value,
    extra_sections_data: formExtraSections.value,
    custom_fields_data: formCustomFields.value,
    tags: formTagsCsv.value
      .split(",")
      .map((tag) => tag.trim())
      .filter(Boolean),
  });
}
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('cancel')">
    <form
      ref="formRef"
      class="pc-modal pc-modal--wide"
      role="dialog"
      aria-modal="true"
      :aria-label="initial ? t('adr.editTitle') : t('adr.createTitle')"
      @submit.prevent="submit"
    >
      <div class="pc-modal__head">
        <h2 class="pc-modal__title">{{ initial ? t("adr.editTitle") : t("adr.createTitle") }}</h2>
        <button type="button" class="pc-icon-btn pc-icon-btn--ghost" :aria-label="t('common.close')" @click="emit('cancel')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
        </button>
      </div>

      <div class="pc-field-row">
        <label v-if="components" class="pc-field">
          <span>{{ t("adr.primaryAsset") }} <span class="adr-form__req">*</span></span>
          <select v-model="formComponentId" required>
            <option v-for="c in components" :key="c.id" :value="c.id">{{ c.name }} ({{ c.type }})</option>
          </select>
        </label>
        <label class="pc-field">
          <span>{{ t("adr.type") }} <span class="adr-form__req">*</span></span>
          <select v-model="formTypeId" required>
            <option v-for="tp in types" :key="tp.id" :value="tp.id">{{ tp.name }}</option>
          </select>
        </label>
      </div>

      <label class="pc-field">
        <span>{{ t("adr.title") }} <span class="adr-form__req">*</span></span>
        <input v-model="formTitle" type="text" required :placeholder="t('adr.titlePlaceholder')" />
      </label>

      <div class="pc-field-row">
        <label class="pc-field">
          <span>{{ t("adr.status") }}</span>
          <select v-model="formStatus">
            <option v-for="st in STATUSES" :key="st" :value="st">{{ t(`adr.statuses.${st}`) }}</option>
          </select>
        </label>
        <label class="pc-field">
          <span>{{ t("adr.decisionDate") }}</span>
          <input v-model="formDecisionDate" type="date" />
        </label>
        <label class="pc-field">
          <span>{{ t("adr.deciders") }}</span>
          <input v-model="formDeciders" type="text" :placeholder="t('adr.decidersPlaceholder')" />
        </label>
      </div>

      <label class="pc-field">
        <span>{{ t("adr.context") }} <span class="adr-form__req">*</span> <span class="adr-form__md">{{ t("adr.markdown") }}</span></span>
        <textarea v-model="formContext" rows="4" required />
      </label>
      <label class="pc-field">
        <span>{{ t("adr.decision") }} <span class="adr-form__req">*</span> <span class="adr-form__md">{{ t("adr.markdown") }}</span></span>
        <textarea v-model="formDecision" rows="4" required />
      </label>

      <label v-for="sec in selectedType?.extra_sections ?? []" :key="sec.key" class="pc-field">
        <span>
          {{ sec.label }}
          <span v-if="sec.is_required" class="adr-form__req">*</span>
          <span class="adr-form__md">{{ t("adr.markdown") }}</span>
        </span>
        <textarea v-model="formExtraSections[sec.key]" rows="3" :placeholder="sec.placeholder" :required="sec.is_required" />
      </label>

      <div v-if="selectedType?.custom_fields?.length" class="pc-field-row">
        <label v-for="fld in selectedType.custom_fields" :key="fld.key" class="pc-field">
          <span>{{ fld.label }} <span v-if="fld.is_required" class="adr-form__req">*</span></span>
          <select v-if="fld.field_type === 'select'" v-model="formCustomFields[fld.key]" :required="fld.is_required">
            <option value="">—</option>
            <option v-for="opt in fld.options ?? []" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
          </select>
          <input v-else-if="fld.field_type === 'checkbox'" v-model="formCustomFields[fld.key]" type="checkbox" />
          <input v-else-if="fld.field_type === 'date'" v-model="formCustomFields[fld.key]" type="date" :required="fld.is_required" />
          <input
            v-else-if="fld.field_type === 'number'"
            v-model.number="formCustomFields[fld.key]"
            type="number"
            :required="fld.is_required"
          />
          <input v-else v-model="formCustomFields[fld.key]" type="text" :required="fld.is_required" />
        </label>
      </div>

      <label class="pc-field">
        <span>{{ t("adr.tags") }}</span>
        <input v-model="formTagsCsv" type="text" placeholder="cloud, security" />
      </label>

      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>

      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('cancel')" />
        <HButton type="submit" :label="initial ? t('adr.saveChanges') : t('adr.create')" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.adr-form__req {
  color: var(--neg-text);
}

.adr-form__md {
  margin-left: 0.25rem;
  font-size: 0.7rem;
  font-weight: 500;
  color: var(--muted);
}
</style>
