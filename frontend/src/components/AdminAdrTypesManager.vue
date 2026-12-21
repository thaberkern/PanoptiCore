<script setup lang="ts">
import { iconEdit, iconTrash } from "@sit-onyx/icons";
import { OnyxButton, OnyxIconButton, OnyxTable, OnyxTag } from "sit-onyx";
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  apiClient,
  type ADRFieldDefDTO,
  type ADRSectionDefDTO,
  type ADRTypeDTO,
  type AttributeFieldType,
  type MetaType,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";
import { confirmDelete } from "@/composables/confirmDelete";
import { vModalEscape } from "@/composables/vModalEscape";

const { t } = useI18n();
const authStore = useAuthStore();
const showForm = ref(false);

function openCreate() {
  resetForm();
  errorMsg.value = "";
  showForm.value = true;
}

function openEdit(tp: ADRTypeDTO) {
  startEdit(tp);
  errorMsg.value = "";
  showForm.value = true;
}

const adrTypes = ref<ADRTypeDTO[]>([]);
const metaTypes = ref<MetaType[]>([]);
const statusMsg = ref("");
const errorMsg = ref("");

const editingId = ref("");
const key = ref("");
const name = ref("");
const description = ref("");
const colorToken = ref("info");
const allowedMetaTypes = ref<string[]>([]);
const extraSections = ref<ADRSectionDefDTO[]>([]);
const customFields = ref<Array<ADRFieldDefDTO & { optionsCsv?: string }>>([]);

function resetForm() {
  editingId.value = "";
  key.value = "";
  name.value = "";
  description.value = "";
  colorToken.value = "info";
  allowedMetaTypes.value = [];
  extraSections.value = [];
  customFields.value = [];
}

function startEdit(t: ADRTypeDTO) {
  editingId.value = t.id;
  key.value = t.key;
  name.value = t.name;
  description.value = t.description;
  colorToken.value = t.color_token || "info";
  allowedMetaTypes.value = [...(t.allowed_meta_types ?? [])];
  extraSections.value = (t.extra_sections ?? []).map((s) => ({ ...s }));
  customFields.value = (t.custom_fields ?? []).map((f) => ({
    ...f,
    optionsCsv: (f.options ?? []).map((o) => o.value).join(", "),
  }));
}

function toggleMetaType(mtKey: string) {
  if (allowedMetaTypes.value.includes(mtKey)) {
    allowedMetaTypes.value = allowedMetaTypes.value.filter((k) => k !== mtKey);
  } else {
    allowedMetaTypes.value = [...allowedMetaTypes.value, mtKey];
  }
}

function addSection() {
  extraSections.value.push({
    key: "",
    label: "",
    description: "",
    placeholder: "",
    is_required: false,
    sort_order: extraSections.value.length + 1,
  });
}

function removeSection(idx: number) {
  extraSections.value.splice(idx, 1);
}

function addField() {
  customFields.value.push({
    key: "",
    label: "",
    field_type: "text" as AttributeFieldType,
    options: [],
    optionsCsv: "",
    is_required: false,
    sort_order: customFields.value.length + 1,
  });
}

function removeField(idx: number) {
  customFields.value.splice(idx, 1);
}

async function loadAll() {
  if (!authStore.accessToken) return;
  try {
    const [typesRes, mm] = await Promise.all([
      apiClient.listADRTypes(authStore.accessToken),
      apiClient.getMetaModel(authStore.accessToken),
    ]);
    adrTypes.value = typesRes.items;
    metaTypes.value = mm.types;
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("adrTypeAdmin.errors.load");
  }
}

async function saveType() {
  if (!authStore.accessToken) return;
  statusMsg.value = "";
  errorMsg.value = "";

  const payload: Omit<ADRTypeDTO, "id"> = {
    key: key.value.trim(),
    name: name.value.trim(),
    description: description.value.trim(),
    color_token: colorToken.value,
    allowed_meta_types: allowedMetaTypes.value,
    extra_sections: extraSections.value.map((s, i) => ({
      ...s,
      key: s.key.trim(),
      label: s.label.trim(),
      sort_order: i + 1,
    })),
    custom_fields: customFields.value.map((f, i) => {
      const opts = (f.optionsCsv ?? "")
        .split(",")
        .map((v) => v.trim())
        .filter(Boolean)
        .map((v) => ({ value: v, label: v }));
      return {
        key: f.key.trim(),
        label: f.label.trim(),
        field_type: f.field_type,
        options: f.field_type === "select" || f.field_type === "multiselect" ? opts : [],
        is_required: f.is_required,
        sort_order: i + 1,
      };
    }),
  };

  try {
    if (editingId.value) {
      await apiClient.updateADRType(authStore.accessToken, editingId.value, payload);
      statusMsg.value = t("adrTypeAdmin.updated");
    } else {
      await apiClient.createADRType(authStore.accessToken, payload);
      statusMsg.value = t("adrTypeAdmin.created");
    }
    resetForm();
    showForm.value = false;
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("adrTypeAdmin.errors.save");
  }
}

async function removeType(id: string) {
  if (!authStore.accessToken) return;
  if (!(await confirmDelete(adrTypes.value.find((tp) => tp.id === id)?.name))) return;
  statusMsg.value = "";
  errorMsg.value = "";
  try {
    await apiClient.deleteADRType(authStore.accessToken, id);
    statusMsg.value = t("adrTypeAdmin.deleted");
    if (editingId.value === id) resetForm();
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : t("adrTypeAdmin.errors.delete");
  }
}

onMounted(loadAll);
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <p class="pc-hint adr-admin__note">{{ t("adrTypeAdmin.coreNote") }}</p>
      <span class="pc-toolbar__spacer" />
      <OnyxButton :label="t('adrTypeAdmin.new')" @click="openCreate" />
    </div>

    <p v-if="statusMsg" class="pc-alert pc-alert--ok" role="status">{{ statusMsg }}</p>
    <p v-if="errorMsg && !showForm" class="pc-alert pc-alert--err" role="alert">{{ errorMsg }}</p>

    <OnyxTable>
      <template #head>
        <tr>
          <th>{{ t("admin.colName") }}</th>
          <th>{{ t("adrTypeAdmin.allowedTypes") }}</th>
          <th>{{ t("adrTypeAdmin.sections") }}</th>
          <th>{{ t("adrTypeAdmin.fields") }}</th>
          <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
        </tr>
      </template>
      <tr v-for="tp in adrTypes" :key="tp.id">
        <td>
          <div class="adr-admin__name">{{ tp.name }}</div>
          <div class="pc-mono pc-muted adr-admin__key">{{ tp.key }}</div>
        </td>
        <td>
          <span v-if="!tp.allowed_meta_types?.length" class="pc-muted">{{ t("adrTypeAdmin.allTypes") }}</span>
          <div v-else class="adr-admin__tags">
            <OnyxTag v-for="mt in tp.allowed_meta_types" :key="mt" :label="mt" color="neutral" />
          </div>
        </td>
        <td>
          <div class="adr-admin__tags">
            <OnyxTag v-for="sec in tp.extra_sections ?? []" :key="sec.key" :label="sec.is_required ? `${sec.label} *` : sec.label" color="info" />
          </div>
        </td>
        <td>
          <div class="adr-admin__tags">
            <OnyxTag
              v-for="f in tp.custom_fields ?? []"
              :key="f.key"
              :label="`${f.label} · ${f.field_type}${f.is_required ? ' *' : ''}`"
              color="neutral"
            />
          </div>
        </td>
        <td class="pc-row-actions">
          <OnyxIconButton :icon="iconEdit" :label="t('common.edit')" color="neutral" @click="openEdit(tp)" />
          <OnyxIconButton :icon="iconTrash" :label="t('common.delete')" color="danger" @click="removeType(tp.id)" />
        </td>
      </tr>
    </OnyxTable>

    <div v-if="showForm" class="pc-modal-backdrop" @click.self="showForm = false">
      <form v-modal-escape="() => (showForm = false)" class="pc-modal pc-modal--wide" role="dialog" aria-modal="true" @submit.prevent="saveType">
        <div class="pc-modal__head">
          <h2 class="pc-modal__title">{{ editingId ? t("adrTypeAdmin.editTitle") : t("adrTypeAdmin.createTitle") }}</h2>
        </div>

        <div class="pc-field-row">
          <label class="pc-field">
            <span>{{ t("admin.colName") }} *</span>
            <input v-model="name" type="text" required placeholder="Make-or-Buy Decision" />
          </label>
          <label class="pc-field">
            <span>{{ t("admin.attrKey") }} *</span>
            <input v-model="key" type="text" required placeholder="make_or_buy" class="pc-mono" />
          </label>
          <label class="pc-field">
            <span>{{ t("adrTypeAdmin.color") }}</span>
            <select v-model="colorToken">
              <option v-for="c in ['info', 'primary', 'success', 'warning', 'danger', 'neutral']" :key="c" :value="c">{{ c }}</option>
            </select>
          </label>
        </div>
        <label class="pc-field">
          <span>{{ t("admin.colDescription") }}</span>
          <input v-model="description" type="text" />
        </label>

        <fieldset class="adr-admin__block">
          <legend>{{ t("adrTypeAdmin.allowedTypesHint") }}</legend>
          <div class="pc-chips">
            <label v-for="mt in metaTypes" :key="mt.key" class="pc-chip" :class="{ 'is-active': allowedMetaTypes.includes(mt.key) }">
              <input type="checkbox" class="pc-sr-only" :checked="allowedMetaTypes.includes(mt.key)" @change="toggleMetaType(mt.key)" />
              {{ mt.label }}
            </label>
          </div>
        </fieldset>

        <fieldset class="adr-admin__block">
          <legend>{{ t("adrTypeAdmin.sections") }}</legend>
          <div v-for="(sec, idx) in extraSections" :key="idx" class="adr-admin__item-row">
            <input v-model="sec.label" type="text" :placeholder="t('adrTypeAdmin.labelPlaceholder')" :aria-label="t('adrTypeAdmin.label')" />
            <input v-model="sec.key" type="text" placeholder="consequences" class="pc-mono" :aria-label="t('admin.attrKey')" />
            <label class="pc-check">
              <input v-model="sec.is_required" type="checkbox" />
              <span>{{ t("adrTypeAdmin.required") }}</span>
            </label>
            <button type="button" class="pc-icon-btn pc-icon-btn--ghost" :aria-label="t('common.delete')" @click="removeSection(idx)">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
            </button>
          </div>
          <button type="button" class="adr-admin__add" @click="addSection">+ {{ t("adrTypeAdmin.addSection") }}</button>
        </fieldset>

        <fieldset class="adr-admin__block">
          <legend>{{ t("adrTypeAdmin.fields") }}</legend>
          <div v-for="(fld, idx) in customFields" :key="idx" class="adr-admin__item-row adr-admin__item-row--field">
            <input v-model="fld.label" type="text" :placeholder="t('adrTypeAdmin.labelPlaceholder')" :aria-label="t('adrTypeAdmin.label')" />
            <input v-model="fld.key" type="text" placeholder="risk_level" class="pc-mono" :aria-label="t('admin.attrKey')" />
            <select v-model="fld.field_type" :aria-label="t('admin.attrType')">
              <option v-for="ft in ['text', 'number', 'select', 'multiselect', 'date', 'checkbox', 'url']" :key="ft" :value="ft">{{ ft }}</option>
            </select>
            <label class="pc-check">
              <input v-model="fld.is_required" type="checkbox" />
              <span>{{ t("adrTypeAdmin.required") }}</span>
            </label>
            <button type="button" class="pc-icon-btn pc-icon-btn--ghost" :aria-label="t('common.delete')" @click="removeField(idx)">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12" /></svg>
            </button>
            <input
              v-if="fld.field_type === 'select' || fld.field_type === 'multiselect'"
              v-model="fld.optionsCsv"
              type="text"
              class="adr-admin__options"
              :placeholder="t('adrTypeAdmin.optionsPlaceholder')"
              :aria-label="t('adrTypeAdmin.optionsPlaceholder')"
            />
          </div>
          <button type="button" class="adr-admin__add" @click="addField">+ {{ t("adrTypeAdmin.addField") }}</button>
        </fieldset>

        <p v-if="errorMsg" class="pc-alert pc-alert--err" role="alert">{{ errorMsg }}</p>
        <div class="pc-form-actions">
          <OnyxButton :label="t('common.cancel')" mode="outline" @click="showForm = false" />
          <OnyxButton :label="t('admin.save')" type="submit" />
        </div>
      </form>
    </div>
  </div>
</template>

<style scoped lang="scss">
.adr-admin__note {
  max-width: 46rem;
  margin: 0;
}

.adr-admin__name {
  font-weight: 500;
}

.adr-admin__key {
  font-size: 0.75rem;
}

.adr-admin__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem;
}

.adr-admin__block {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  margin: 0;
  padding: 0.75rem 0.9rem;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius);

  legend {
    padding: 0 0.3rem;
    font-size: 0.8rem;
    font-weight: 500;
    color: var(--muted);
  }
}

.adr-admin__item-row {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) auto auto;
  gap: 0.5rem;
  align-items: center;

  &--field {
    grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) 8.5rem auto auto;
  }
}

.adr-admin__options {
  grid-column: 1 / 4;
}

.adr-admin__add {
  align-self: flex-start;
  border: none;
  background: none;
  padding: 0.2rem 0;
  font: inherit;
  font-size: 0.85rem;
  font-weight: 500;
  color: var(--accent-strong);
  cursor: pointer;

  &:hover {
    text-decoration: underline;
  }
}
</style>
