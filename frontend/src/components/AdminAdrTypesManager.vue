<script setup lang="ts">
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxInput, OnyxTable, OnyxTag } from "sit-onyx";
import { onMounted, ref } from "vue";
import {
  apiClient,
  type ADRFieldDefDTO,
  type ADRSectionDefDTO,
  type ADRTypeDTO,
  type AttributeFieldType,
  type MetaType,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const authStore = useAuthStore();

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
    errorMsg.value = err instanceof Error ? err.message : "Failed to load ADR types";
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
      statusMsg.value = "ADR type updated.";
    } else {
      await apiClient.createADRType(authStore.accessToken, payload);
      statusMsg.value = "ADR type created.";
    }
    resetForm();
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to save ADR type";
  }
}

async function removeType(id: string) {
  if (!authStore.accessToken) return;
  statusMsg.value = "";
  errorMsg.value = "";
  try {
    await apiClient.deleteADRType(authStore.accessToken, id);
    statusMsg.value = "ADR type deleted.";
    if (editingId.value === id) resetForm();
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to delete ADR type";
  }
}

onMounted(loadAll);
</script>

<template>
  <div class="adr-admin">
    <div class="adr-admin__core-note">
      <strong>Mandatory Core Fields (always included in every ADR type):</strong>
      Title, Status, Primary Asset, Related Assets, Decision Date, Deciders, Tags,
      <em>Context &amp; Problem Statement</em> (Markdown), and <em>Decision / Outcome</em> (Markdown).
      Configure only additional type-specific sections and fields below.
    </div>

    <p v-if="statusMsg" class="adr-admin__msg adr-admin__msg--ok">{{ statusMsg }}</p>
    <p v-if="errorMsg" class="adr-admin__msg adr-admin__msg--err">{{ errorMsg }}</p>

    <OnyxTable striped>
      <template #head>
        <tr>
          <th>Key / Name</th>
          <th>Allowed Assets</th>
          <th>Extra Markdown Sections</th>
          <th>Custom Fields</th>
          <th>Actions</th>
        </tr>
      </template>
      <tr v-for="t in adrTypes" :key="t.id">
        <td>
          <strong>{{ t.name }}</strong>
          <div class="adr-admin__sub">{{ t.key }}</div>
        </td>
        <td>
          <span v-if="!t.allowed_meta_types?.length" class="adr-admin__sub">All Asset Types</span>
          <div v-else class="adr-admin__tags">
            <OnyxTag v-for="mt in t.allowed_meta_types" :key="mt" :label="mt" color="neutral" density="compact" />
          </div>
        </td>
        <td>
          <div class="adr-admin__tags">
            <OnyxTag
              v-for="s in t.extra_sections ?? []"
              :key="s.key"
              :label="s.is_required ? `${s.label} *` : s.label"
              color="info"
              density="compact"
            />
          </div>
        </td>
        <td>
          <div class="adr-admin__tags">
            <OnyxTag
              v-for="f in t.custom_fields ?? []"
              :key="f.key"
              :label="`${f.label} (${f.field_type})${f.is_required ? ' *' : ''}`"
              color="neutral"
              density="compact"
            />
          </div>
        </td>
        <td class="adr-admin__row-actions">
          <OnyxButton label="Edit" mode="plain" density="compact" @click="startEdit(t)" />
          <OnyxButton label="Delete" color="danger" mode="plain" density="compact" @click="removeType(t.id)" />
        </td>
      </tr>
    </OnyxTable>

    <OnyxCard>
      <OnyxHeadline is="h3">{{ editingId ? "Edit ADR Type" : "Create ADR Type" }}</OnyxHeadline>
      <div class="adr-admin__grid">
        <OnyxInput v-model="key" label="Key" placeholder="e.g. make_or_buy" />
        <OnyxInput v-model="name" label="Name" placeholder="e.g. Make-or-Buy Decision" />
        <OnyxInput v-model="description" label="Description" />
        <label class="adr-admin__field">
          <span>Badge Color</span>
          <select v-model="colorToken" class="adr-admin__select">
            <option value="info">Info</option>
            <option value="primary">Primary</option>
            <option value="success">Success</option>
            <option value="warning">Warning</option>
            <option value="danger">Danger</option>
            <option value="neutral">Neutral</option>
          </select>
        </label>
      </div>

      <div class="adr-admin__block">
        <span class="adr-admin__block-title">Allowed Asset Types (leave all unchecked for all types)</span>
        <div class="adr-admin__checks">
          <label v-for="mt in metaTypes" :key="mt.key" class="adr-admin__check">
            <input
              type="checkbox"
              :checked="allowedMetaTypes.includes(mt.key)"
              @change="toggleMetaType(mt.key)"
            />
            <span>{{ mt.label }}</span>
          </label>
        </div>
      </div>

      <div class="adr-admin__block">
        <div class="adr-admin__block-head">
          <span class="adr-admin__block-title">Additional Markdown Sections</span>
          <OnyxButton label="+ Add Section" mode="outline" density="compact" @click="addSection" />
        </div>
        <div v-for="(sec, idx) in extraSections" :key="idx" class="adr-admin__item-row">
          <input v-model="sec.key" class="adr-admin__input" placeholder="key (e.g. consequences)" />
          <input v-model="sec.label" class="adr-admin__input" placeholder="Label (e.g. Consequences)" />
          <label class="adr-admin__check">
            <input v-model="sec.is_required" type="checkbox" />
            <span>Required</span>
          </label>
          <OnyxButton label="×" color="danger" mode="plain" density="compact" @click="removeSection(idx)" />
        </div>
      </div>

      <div class="adr-admin__block">
        <div class="adr-admin__block-head">
          <span class="adr-admin__block-title">Additional Structured Fields</span>
          <OnyxButton label="+ Add Field" mode="outline" density="compact" @click="addField" />
        </div>
        <div v-for="(fld, idx) in customFields" :key="idx" class="adr-admin__item-row">
          <input v-model="fld.key" class="adr-admin__input" placeholder="key (e.g. risk_level)" />
          <input v-model="fld.label" class="adr-admin__input" placeholder="Label (e.g. Risk Level)" />
          <select v-model="fld.field_type" class="adr-admin__select">
            <option value="text">text</option>
            <option value="number">number</option>
            <option value="select">select</option>
            <option value="multiselect">multiselect</option>
            <option value="date">date</option>
            <option value="checkbox">checkbox</option>
            <option value="url">url</option>
          </select>
          <input
            v-if="fld.field_type === 'select' || fld.field_type === 'multiselect'"
            v-model="fld.optionsCsv"
            class="adr-admin__input"
            placeholder="Options (comma-separated)"
          />
          <label class="adr-admin__check">
            <input v-model="fld.is_required" type="checkbox" />
            <span>Required</span>
          </label>
          <OnyxButton label="×" color="danger" mode="plain" density="compact" @click="removeField(idx)" />
        </div>
      </div>

      <div class="adr-admin__actions">
        <OnyxButton :label="editingId ? 'Update ADR Type' : 'Create ADR Type'" @click="saveType" />
        <OnyxButton v-if="editingId" label="Cancel" mode="outline" @click="resetForm" />
      </div>
    </OnyxCard>
  </div>
</template>

<style scoped lang="scss">
.adr-admin {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-md);

  &__core-note {
    padding: 0.7rem 0.9rem;
    border-radius: 10px;
    background: var(--surface-2, var(--onyx-color-base-background-tinted));
    border: 1px solid var(--border, var(--onyx-color-component-border-neutral));
    font-size: 0.85rem;
    color: var(--muted, var(--onyx-color-text-icons-neutral-medium));
  }

  &__sub {
    font-size: 0.78rem;
    color: var(--muted, var(--onyx-color-text-icons-neutral-medium));
  }

  &__tags {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }

  &__row-actions {
    display: flex;
    gap: 0.25rem;
  }

  &__grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
    gap: var(--onyx-spacing-sm);
    margin-top: var(--onyx-spacing-sm);
  }

  &__field {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font-size: 0.85rem;
  }

  &__select,
  &__input {
    padding: 0.42rem 0.6rem;
    border-radius: 8px;
    border: 1px solid var(--border-strong, var(--onyx-color-component-border-neutral));
    background: var(--surface, var(--onyx-color-base-background-blank));
    color: var(--foreground, var(--onyx-color-text-icons-neutral-intense));
    font-size: 0.85rem;
  }

  &__block {
    margin-top: var(--onyx-spacing-md);
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }

  &__block-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  &__block-title {
    font-size: 0.82rem;
    font-weight: 600;
    color: var(--foreground, var(--onyx-color-text-icons-neutral-intense));
  }

  &__checks {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem;
  }

  &__check {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.82rem;
  }

  &__item-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.45rem;
  }

  &__actions {
    margin-top: var(--onyx-spacing-md);
    display: flex;
    gap: 0.5rem;
  }

  &__msg {
    margin: 0;
    font-size: 0.85rem;
    &--ok {
      color: var(--accent-text, var(--onyx-color-text-icons-success-intense));
    }
    &--err {
      color: var(--neg, var(--onyx-color-text-icons-danger-intense));
    }
  }
}
</style>
