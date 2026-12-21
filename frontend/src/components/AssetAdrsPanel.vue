<script setup lang="ts">
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxLink, OnyxTag } from "sit-onyx";
import { computed, onMounted, ref, watch } from "vue";
import {
  apiClient,
  type ADRStatus,
  type ADRTypeDTO,
  type ArchitectureDecisionDTO,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const props = defineProps<{
  componentId: string;
  componentType: string;
}>();

const authStore = useAuthStore();

const adrs = ref<ArchitectureDecisionDTO[]>([]);
const adrTypes = ref<ADRTypeDTO[]>([]);
const includeDescendants = ref(true);
const loading = ref(false);
const errorMsg = ref("");
const statusMsg = ref("");
const expandedId = ref("");

// Editor state
const showForm = ref(false);
const editingId = ref("");
const editingVersion = ref(0);
const formTypeId = ref("");
const formTitle = ref("");
const formStatus = ref<ADRStatus>("Proposed");
const formDecisionDate = ref("");
const formDeciders = ref("");
const formContext = ref("");
const formDecision = ref("");
const formExtraSections = ref<Record<string, string>>({});
const formCustomFields = ref<Record<string, any>>({});
const formTagsCsv = ref("");

const canWrite = computed(() => {
  const roles = authStore.principal?.roles ?? [];
  return roles.includes("Contributor") || roles.includes("Architect") || roles.includes("Admin");
});

const canDelete = computed(() => {
  const roles = authStore.principal?.roles ?? [];
  return roles.includes("Architect") || roles.includes("Admin");
});

const allowedTypes = computed(() =>
  adrTypes.value.filter(
    (t) => !t.allowed_meta_types?.length || t.allowed_meta_types.includes(props.componentType),
  ),
);

const selectedType = computed(() =>
  adrTypes.value.find((t) => t.id === formTypeId.value) ?? allowedTypes.value[0] ?? null,
);

function statusColor(status: ADRStatus): "success" | "warning" | "danger" | "info" | "neutral" {
  switch (status) {
    case "Accepted":
      return "success";
    case "Proposed":
      return "info";
    case "Deprecated":
      return "warning";
    case "Rejected":
      return "danger";
    default:
      return "neutral";
  }
}

function openCreateForm() {
  editingId.value = "";
  editingVersion.value = 0;
  formTypeId.value = allowedTypes.value[0]?.id ?? "";
  formTitle.value = "";
  formStatus.value = "Proposed";
  formDecisionDate.value = "";
  formDeciders.value = authStore.principal?.displayName ?? "";
  formContext.value = "";
  formDecision.value = "";
  formExtraSections.value = {};
  formCustomFields.value = {};
  formTagsCsv.value = "";
  showForm.value = true;
}

function openEditForm(adr: ArchitectureDecisionDTO) {
  editingId.value = adr.id;
  editingVersion.value = adr.version;
  formTypeId.value = adr.adr_type_id;
  formTitle.value = adr.title;
  formStatus.value = adr.status;
  formDecisionDate.value = adr.decision_date ?? "";
  formDeciders.value = adr.deciders ?? "";
  formContext.value = adr.context ?? "";
  formDecision.value = adr.decision ?? "";
  formExtraSections.value = { ...(adr.extra_sections_data ?? {}) };
  formCustomFields.value = { ...(adr.custom_fields_data ?? {}) };
  formTagsCsv.value = (adr.tags ?? []).join(", ");
  showForm.value = true;
}

async function loadData() {
  if (!authStore.accessToken || !props.componentId) return;
  loading.value = true;
  errorMsg.value = "";
  try {
    const [adrRes, typesRes] = await Promise.all([
      apiClient.listADRs(authStore.accessToken, {
        component_id: props.componentId,
        include_descendants: includeDescendants.value,
      }),
      apiClient.listADRTypes(authStore.accessToken),
    ]);
    adrs.value = adrRes.items;
    adrTypes.value = typesRes.items;
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to load ADRs";
  } finally {
    loading.value = false;
  }
}

async function saveADR() {
  if (!authStore.accessToken) return;
  errorMsg.value = "";
  statusMsg.value = "";
  const tags = formTagsCsv.value
    .split(",")
    .map((t) => t.trim())
    .filter(Boolean);

  const payload: Partial<ArchitectureDecisionDTO> = {
    adr_type_id: formTypeId.value,
    component_id: props.componentId,
    title: formTitle.value.trim(),
    status: formStatus.value,
    decision_date: formDecisionDate.value.trim() || null,
    deciders: formDeciders.value.trim(),
    context: formContext.value,
    decision: formDecision.value,
    extra_sections_data: formExtraSections.value,
    custom_fields_data: formCustomFields.value,
    tags,
  };

  try {
    if (editingId.value) {
      await apiClient.updateADR(authStore.accessToken, editingId.value, payload, editingVersion.value);
      statusMsg.value = "ADR updated.";
    } else {
      await apiClient.createADR(authStore.accessToken, payload);
      statusMsg.value = "ADR created.";
    }
    showForm.value = false;
    await loadData();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to save ADR";
  }
}

async function removeADR(id: string) {
  if (!authStore.accessToken) return;
  errorMsg.value = "";
  statusMsg.value = "";
  try {
    await apiClient.deleteADR(authStore.accessToken, id);
    statusMsg.value = "ADR deleted.";
    await loadData();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to delete ADR";
  }
}

function typeById(id: string): ADRTypeDTO | undefined {
  return adrTypes.value.find((t) => t.id === id);
}

watch(() => props.componentId, loadData);
watch(includeDescendants, loadData);
onMounted(loadData);
</script>

<template>
  <OnyxCard class="asset-adrs">
    <div class="asset-adrs__head">
      <div>
        <OnyxHeadline is="h2">Architecture Decision Records (ADRs)</OnyxHeadline>
        <label class="asset-adrs__toggle">
          <input v-model="includeDescendants" type="checkbox" />
          <span>Include descendant assets (Rollup)</span>
        </label>
      </div>
      <OnyxButton v-if="canWrite && !showForm" label="+ New ADR" density="compact" @click="openCreateForm" />
    </div>

    <p v-if="statusMsg" class="asset-adrs__msg asset-adrs__msg--ok">{{ statusMsg }}</p>
    <p v-if="errorMsg" class="asset-adrs__msg asset-adrs__msg--err">{{ errorMsg }}</p>

    <!-- Create / Edit Form -->
    <form v-if="showForm" class="adr-form" @submit.prevent="saveADR">
      <div class="adr-form__grid">
        <label class="adr-form__field">
          <span>ADR Type *</span>
          <select v-model="formTypeId" class="adr-form__input" required>
            <option v-for="t in allowedTypes" :key="t.id" :value="t.id">{{ t.name }}</option>
          </select>
        </label>
        <label class="adr-form__field">
          <span>Title *</span>
          <input v-model="formTitle" class="adr-form__input" required placeholder="Decision title..." />
        </label>
        <label class="adr-form__field">
          <span>Status</span>
          <select v-model="formStatus" class="adr-form__input">
            <option value="Draft">Draft</option>
            <option value="Proposed">Proposed</option>
            <option value="Accepted">Accepted</option>
            <option value="Deprecated">Deprecated</option>
            <option value="Rejected">Rejected</option>
          </select>
        </label>
        <label class="adr-form__field">
          <span>Decision Date</span>
          <input v-model="formDecisionDate" type="date" class="adr-form__input" />
        </label>
        <label class="adr-form__field">
          <span>Deciders</span>
          <input v-model="formDeciders" class="adr-form__input" placeholder="e.g. Architecture Board" />
        </label>
        <label class="adr-form__field">
          <span>Tags (comma-separated)</span>
          <input v-model="formTagsCsv" class="adr-form__input" placeholder="cloud, security" />
        </label>
      </div>

      <!-- Mandatory Core Markdown Sections -->
      <label class="adr-form__field">
        <span>Context &amp; Problem Statement * (Markdown)</span>
        <textarea v-model="formContext" rows="3" class="adr-form__textarea" required />
      </label>
      <label class="adr-form__field">
        <span>Decision / Outcome * (Markdown)</span>
        <textarea v-model="formDecision" rows="3" class="adr-form__textarea" required />
      </label>

      <!-- Type-Specific Extra Markdown Sections -->
      <label
        v-for="sec in selectedType?.extra_sections ?? []"
        :key="sec.key"
        class="adr-form__field"
      >
        <span>{{ sec.label }} {{ sec.is_required ? "*" : "" }} (Markdown)</span>
        <textarea
          v-model="formExtraSections[sec.key]"
          rows="3"
          class="adr-form__textarea"
          :placeholder="sec.placeholder"
          :required="sec.is_required"
        />
      </label>

      <!-- Type-Specific Custom Fields -->
      <div v-if="selectedType?.custom_fields?.length" class="adr-form__grid">
        <label v-for="fld in selectedType.custom_fields" :key="fld.key" class="adr-form__field">
          <span>{{ fld.label }} {{ fld.is_required ? "*" : "" }}</span>
          <select
            v-if="fld.field_type === 'select'"
            v-model="formCustomFields[fld.key]"
            class="adr-form__input"
            :required="fld.is_required"
          >
            <option value="">—</option>
            <option v-for="opt in fld.options ?? []" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </option>
          </select>
          <input
            v-else-if="fld.field_type === 'checkbox'"
            v-model="formCustomFields[fld.key]"
            type="checkbox"
          />
          <input
            v-else-if="fld.field_type === 'date'"
            v-model="formCustomFields[fld.key]"
            type="date"
            class="adr-form__input"
            :required="fld.is_required"
          />
          <input
            v-else-if="fld.field_type === 'number'"
            v-model.number="formCustomFields[fld.key]"
            type="number"
            class="adr-form__input"
            :required="fld.is_required"
          />
          <input
            v-else
            v-model="formCustomFields[fld.key]"
            type="text"
            class="adr-form__input"
            :required="fld.is_required"
          />
        </label>
      </div>

      <div class="adr-form__actions">
        <OnyxButton type="submit" :label="editingId ? 'Save Changes' : 'Create ADR'" density="compact" />
        <OnyxButton type="button" label="Cancel" mode="outline" density="compact" @click="showForm = false" />
      </div>
    </form>

    <p v-if="loading && adrs.length === 0" class="asset-adrs__empty">Loading ADRs…</p>
    <p v-else-if="adrs.length === 0" class="asset-adrs__empty">
      No Architecture Decision Records linked to this asset yet.
    </p>

    <div v-else class="adr-list">
      <div v-for="adr in adrs" :key="adr.id" class="adr-item">
        <div class="adr-item__row" @click="expandedId = expandedId === adr.id ? '' : adr.id">
          <div class="adr-item__left">
            <span class="adr-item__code">{{ adr.code }}</span>
            <strong>{{ adr.title }}</strong>
            <OnyxTag :label="adr.status" :color="statusColor(adr.status)" density="compact" />
            <OnyxTag v-if="adr.adr_type_name" :label="adr.adr_type_name" color="neutral" density="compact" />
            <span v-if="adr.component_id !== componentId && adr.component_name" class="adr-item__origin">
              via <OnyxLink :href="`/inventory/${adr.component_id}`" @click.stop>{{ adr.component_name }}</OnyxLink>
            </span>
          </div>
          <div class="adr-item__meta">
            <span v-if="adr.decision_date">{{ adr.decision_date }}</span>
            <OnyxButton v-if="canWrite" label="Edit" mode="plain" density="compact" @click.stop="openEditForm(adr)" />
            <OnyxButton v-if="canDelete" label="Delete" color="danger" mode="plain" density="compact" @click.stop="removeADR(adr.id)" />
          </div>
        </div>

        <div v-if="expandedId === adr.id" class="adr-item__detail">
          <div class="adr-item__section">
            <h4>Context &amp; Problem Statement</h4>
            <pre class="adr-item__md">{{ adr.context }}</pre>
          </div>
          <div class="adr-item__section">
            <h4>Decision / Outcome</h4>
            <pre class="adr-item__md">{{ adr.decision }}</pre>
          </div>
          <div
            v-for="sec in typeById(adr.adr_type_id)?.extra_sections ?? []"
            :key="sec.key"
            class="adr-item__section"
          >
            <template v-if="adr.extra_sections_data?.[sec.key]">
              <h4>{{ sec.label }}</h4>
              <pre class="adr-item__md">{{ adr.extra_sections_data[sec.key] }}</pre>
            </template>
          </div>
          <div v-if="Object.keys(adr.custom_fields_data ?? {}).length > 0" class="adr-item__fields">
            <span v-for="(val, k) in adr.custom_fields_data" :key="k" class="adr-item__field-chip">
              <strong>{{ k }}:</strong> {{ val }}
            </span>
          </div>
        </div>
      </div>
    </div>
  </OnyxCard>
</template>

<style scoped lang="scss">
.asset-adrs {
  display: flex;
  flex-direction: column;
  gap: var(--onyx-spacing-sm);

  &__head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--onyx-spacing-sm);
  }

  &__toggle {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    margin-top: 0.25rem;
    font-size: 0.82rem;
    color: var(--muted, var(--onyx-color-text-icons-neutral-medium));
  }

  &__empty {
    margin: 0;
    font-size: 0.85rem;
    color: var(--muted, var(--onyx-color-text-icons-neutral-medium));
  }

  &__msg {
    margin: 0;
    font-size: 0.85rem;
    &--ok { color: var(--accent-text, var(--onyx-color-text-icons-success-intense)); }
    &--err { color: var(--neg, var(--onyx-color-text-icons-danger-intense)); }
  }
}

.adr-form {
  display: flex;
  flex-direction: column;
  gap: 0.7rem;
  padding: 0.9rem;
  border-radius: 10px;
  border: 1px solid var(--border, var(--onyx-color-component-border-neutral));
  background: var(--surface-2, var(--onyx-color-base-background-tinted));

  &__grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
    gap: 0.6rem;
  }

  &__field {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    font-size: 0.82rem;
    font-weight: 500;
  }

  &__input,
  &__textarea {
    width: 100%;
    padding: 0.45rem 0.6rem;
    border-radius: 8px;
    border: 1px solid var(--border-strong, var(--onyx-color-component-border-neutral));
    background: var(--surface, var(--onyx-color-base-background-blank));
    color: var(--foreground, var(--onyx-color-text-icons-neutral-intense));
    font: inherit;
  }

  &__textarea {
    font-family: var(--font-mono, monospace);
    font-size: 0.82rem;
    resize: vertical;
  }

  &__actions {
    display: flex;
    gap: 0.5rem;
  }
}

.adr-list {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
}

.adr-item {
  border: 1px solid var(--border, var(--onyx-color-component-border-neutral));
  border-radius: 10px;
  overflow: hidden;

  &__row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.6rem 0.8rem;
    cursor: pointer;

    &:hover {
      background: var(--hover, var(--onyx-color-base-background-tinted));
    }
  }

  &__left {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.45rem;
  }

  &__code {
    font-family: var(--font-mono, monospace);
    font-size: 0.78rem;
    font-weight: 700;
    color: var(--accent-text, var(--onyx-color-text-icons-primary-intense));
  }

  &__origin,
  &__meta {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.8rem;
    color: var(--muted, var(--onyx-color-text-icons-neutral-medium));
  }

  &__detail {
    padding: 0.75rem 0.9rem;
    border-top: 1px solid var(--border, var(--onyx-color-component-border-neutral));
    background: var(--surface-2, var(--onyx-color-base-background-tinted));
    display: flex;
    flex-direction: column;
    gap: 0.65rem;
  }

  &__section h4 {
    margin: 0 0 0.25rem;
    font-size: 0.82rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted, var(--onyx-color-text-icons-neutral-medium));
  }

  &__md {
    margin: 0;
    white-space: pre-wrap;
    font-family: inherit;
    font-size: 0.875rem;
    line-height: 1.5;
  }

  &__fields {
    display: flex;
    flex-wrap: wrap;
    gap: 0.45rem;
  }

  &__field-chip {
    font-size: 0.78rem;
    padding: 0.2rem 0.5rem;
    border-radius: 6px;
    background: var(--surface, var(--onyx-color-base-background-blank));
    border: 1px solid var(--border, var(--onyx-color-component-border-neutral));
  }
}
</style>
