<script setup lang="ts">
import { OnyxButton, OnyxCard, OnyxHeadline, OnyxLink, OnyxPageLayout, OnyxTag } from "sit-onyx";
import { computed, onMounted, ref } from "vue";
import {
  apiClient,
  type ADRStatus,
  type ADRTypeDTO,
  type ArchitectureDecisionDTO,
  type ComponentDTO,
} from "@/api/client";
import { useAuthStore } from "@/stores/auth";

const authStore = useAuthStore();

const adrs = ref<ArchitectureDecisionDTO[]>([]);
const adrTypes = ref<ADRTypeDTO[]>([]);
const components = ref<ComponentDTO[]>([]);
const searchQuery = ref("");
const activeStatus = ref<ADRStatus | "">("");
const selectedTypeId = ref("");
const loading = ref(false);
const errorMsg = ref("");
const statusMsg = ref("");
const expandedId = ref("");

// Quick create form
const showCreate = ref(false);
const formComponentId = ref("");
const formTypeId = ref("");
const formTitle = ref("");
const formStatus = ref<ADRStatus>("Proposed");
const formDeciders = ref("");
const formContext = ref("");
const formDecision = ref("");
const formExtraSections = ref<Record<string, string>>({});
const formCustomFields = ref<Record<string, any>>({});

const STATUSES: ADRStatus[] = ["Draft", "Proposed", "Accepted", "Deprecated", "Rejected"];

const canWrite = computed(() => {
  const roles = authStore.principal?.roles ?? [];
  return roles.includes("Contributor") || roles.includes("Architect") || roles.includes("Admin");
});

const selectedType = computed(() => adrTypes.value.find((t) => t.id === formTypeId.value) ?? null);

const filteredAdrs = computed(() => {
  const q = searchQuery.value.trim().toLowerCase();
  return adrs.value.filter((a) => {
    if (activeStatus.value && a.status !== activeStatus.value) return false;
    if (selectedTypeId.value && a.adr_type_id !== selectedTypeId.value) return false;
    if (q) {
      const hay = `${a.code} ${a.title} ${a.component_name ?? ""} ${a.context} ${a.decision} ${a.deciders}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    return true;
  });
});

function statusCount(st: ADRStatus): number {
  return adrs.value.filter((a) => a.status === st).length;
}

function statusColor(status: ADRStatus): "success" | "warning" | "danger" | "info" | "neutral" {
  switch (status) {
    case "Accepted": return "success";
    case "Proposed": return "info";
    case "Deprecated": return "warning";
    case "Rejected": return "danger";
    default: return "neutral";
  }
}

function openCreate() {
  formComponentId.value = components.value[0]?.id ?? "";
  formTypeId.value = adrTypes.value[0]?.id ?? "";
  formTitle.value = "";
  formStatus.value = "Proposed";
  formDeciders.value = authStore.principal?.displayName ?? "";
  formContext.value = "";
  formDecision.value = "";
  formExtraSections.value = {};
  formCustomFields.value = {};
  showCreate.value = true;
}

async function loadAll() {
  if (!authStore.accessToken) return;
  loading.value = true;
  errorMsg.value = "";
  try {
    const [adrRes, typesRes, compRes] = await Promise.all([
      apiClient.listADRs(authStore.accessToken, { limit: 200 }),
      apiClient.listADRTypes(authStore.accessToken),
      apiClient.listComponents(authStore.accessToken, { limit: 200 }),
    ]);
    adrs.value = adrRes.items;
    adrTypes.value = typesRes.items;
    components.value = compRes.items;
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to load ADRs";
  } finally {
    loading.value = false;
  }
}

async function createADR() {
  if (!authStore.accessToken) return;
  errorMsg.value = "";
  statusMsg.value = "";
  try {
    await apiClient.createADR(authStore.accessToken, {
      component_id: formComponentId.value,
      adr_type_id: formTypeId.value,
      title: formTitle.value.trim(),
      status: formStatus.value,
      deciders: formDeciders.value.trim(),
      context: formContext.value,
      decision: formDecision.value,
      extra_sections_data: formExtraSections.value,
      custom_fields_data: formCustomFields.value,
    });
    showCreate.value = false;
    statusMsg.value = "ADR created.";
    await loadAll();
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : "Failed to create ADR";
  }
}

onMounted(loadAll);
</script>

<template>
  <OnyxPageLayout>
    <div class="adr-page">
      <div class="adr-page__head">
        <div>
          <OnyxHeadline is="h1">Architecture Decision Records</OnyxHeadline>
          <p class="adr-page__sub">
            Central directory of all asset-linked Architecture Decision Records across PanoptiCore
          </p>
        </div>
        <OnyxButton v-if="canWrite && !showCreate" label="+ New ADR" @click="openCreate" />
      </div>

      <div class="adr-page__toolbar">
        <input
          v-model="searchQuery"
          type="search"
          class="adr-page__input"
          placeholder="Search ADR code, title, asset, context..."
        />

        <select v-model="selectedTypeId" class="adr-page__input">
          <option value="">All ADR Types</option>
          <option v-for="t in adrTypes" :key="t.id" :value="t.id">{{ t.name }}</option>
        </select>

        <div class="adr-page__pills">
          <button
            v-for="st in STATUSES"
            :key="st"
            type="button"
            class="adr-pill"
            :class="{ 'adr-pill--active': activeStatus === st }"
            @click="activeStatus = activeStatus === st ? '' : st"
          >
            {{ st }} ({{ statusCount(st) }})
          </button>
        </div>
      </div>

      <p v-if="statusMsg" class="adr-page__msg adr-page__msg--ok">{{ statusMsg }}</p>
      <p v-if="errorMsg" class="adr-page__msg adr-page__msg--err">{{ errorMsg }}</p>

      <OnyxCard v-if="showCreate">
        <OnyxHeadline is="h2">Create Architecture Decision Record</OnyxHeadline>
        <form class="adr-form" @submit.prevent="createADR">
          <div class="adr-form__grid">
            <label class="adr-form__field">
              <span>Primary Asset *</span>
              <select v-model="formComponentId" class="adr-page__input" required>
                <option v-for="c in components" :key="c.id" :value="c.id">
                  {{ c.name }} ({{ c.type }})
                </option>
              </select>
            </label>
            <label class="adr-form__field">
              <span>ADR Type *</span>
              <select v-model="formTypeId" class="adr-page__input" required>
                <option v-for="t in adrTypes" :key="t.id" :value="t.id">{{ t.name }}</option>
              </select>
            </label>
            <label class="adr-form__field">
              <span>Title *</span>
              <input v-model="formTitle" class="adr-page__input" required />
            </label>
            <label class="adr-form__field">
              <span>Status</span>
              <select v-model="formStatus" class="adr-page__input">
                <option v-for="st in STATUSES" :key="st" :value="st">{{ st }}</option>
              </select>
            </label>
          </div>

          <label class="adr-form__field">
            <span>Context &amp; Problem Statement * (Markdown)</span>
            <textarea v-model="formContext" rows="3" class="adr-form__textarea" required />
          </label>
          <label class="adr-form__field">
            <span>Decision / Outcome * (Markdown)</span>
            <textarea v-model="formDecision" rows="3" class="adr-form__textarea" required />
          </label>

          <label
            v-for="sec in selectedType?.extra_sections ?? []"
            :key="sec.key"
            class="adr-form__field"
          >
            <span>{{ sec.label }} {{ sec.is_required ? "*" : "" }}</span>
            <textarea
              v-model="formExtraSections[sec.key]"
              rows="2"
              class="adr-form__textarea"
              :required="sec.is_required"
            />
          </label>

          <div v-if="selectedType?.custom_fields?.length" class="adr-form__grid">
            <label v-for="fld in selectedType.custom_fields" :key="fld.key" class="adr-form__field">
              <span>{{ fld.label }} {{ fld.is_required ? "*" : "" }}</span>
              <select
                v-if="fld.field_type === 'select'"
                v-model="formCustomFields[fld.key]"
                class="adr-page__input"
                :required="fld.is_required"
              >
                <option value="">—</option>
                <option v-for="opt in fld.options ?? []" :key="opt.value" :value="opt.value">
                  {{ opt.label }}
                </option>
              </select>
              <input
                v-else-if="fld.field_type === 'date'"
                v-model="formCustomFields[fld.key]"
                type="date"
                class="adr-page__input"
                :required="fld.is_required"
              />
              <input
                v-else
                v-model="formCustomFields[fld.key]"
                type="text"
                class="adr-page__input"
                :required="fld.is_required"
              />
            </label>
          </div>

          <div class="adr-form__actions">
            <OnyxButton type="submit" label="Create ADR" />
            <OnyxButton type="button" label="Cancel" mode="outline" @click="showCreate = false" />
          </div>
        </form>
      </OnyxCard>

      <p v-if="loading && adrs.length === 0" class="adr-page__sub">Loading ADRs…</p>
      <p v-else-if="filteredAdrs.length === 0" class="adr-page__sub">No ADRs found.</p>

      <div v-else class="adr-list">
        <OnyxCard v-for="adr in filteredAdrs" :key="adr.id" class="adr-card">
          <div class="adr-card__row" @click="expandedId = expandedId === adr.id ? '' : adr.id">
            <div class="adr-card__main">
              <span class="adr-card__code">{{ adr.code }}</span>
              <strong>{{ adr.title }}</strong>
              <OnyxTag :label="adr.status" :color="statusColor(adr.status)" density="compact" />
              <OnyxTag v-if="adr.adr_type_name" :label="adr.adr_type_name" color="neutral" density="compact" />
            </div>
            <div class="adr-card__meta">
              <OnyxLink :href="`/inventory/${adr.component_id}`" @click.stop>
                {{ adr.component_name || adr.component_id }} ({{ adr.component_type }})
              </OnyxLink>
              <span v-if="adr.decision_date">· {{ adr.decision_date }}</span>
            </div>
          </div>

          <div v-if="expandedId === adr.id" class="adr-card__body">
            <div>
              <h4>Context</h4>
              <pre class="adr-card__md">{{ adr.context }}</pre>
            </div>
            <div>
              <h4>Decision</h4>
              <pre class="adr-card__md">{{ adr.decision }}</pre>
            </div>
            <div v-for="(val, key) in adr.extra_sections_data" :key="key">
              <template v-if="val">
                <h4>{{ key }}</h4>
                <pre class="adr-card__md">{{ val }}</pre>
              </template>
            </div>
          </div>
        </OnyxCard>
      </div>
    </div>
  </OnyxPageLayout>
</template>

<style scoped lang="scss">
.adr-page {
  display: flex;
  flex-direction: column;
  gap: 1rem;

  &__head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
  }

  &__sub {
    margin: 0.2rem 0 0;
    color: var(--muted, var(--onyx-color-text-icons-neutral-medium));
    font-size: 0.875rem;
  }

  &__toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }

  &__input {
    padding: 0.45rem 0.65rem;
    border-radius: 8px;
    border: 1px solid var(--border-strong, var(--onyx-color-component-border-neutral));
    background: var(--surface, var(--onyx-color-base-background-blank));
    color: var(--foreground, var(--onyx-color-text-icons-neutral-intense));
    font-size: 0.85rem;
  }

  &__pills {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }

  &__msg {
    margin: 0;
    font-size: 0.85rem;
    &--ok { color: var(--accent-text); }
    &--err { color: var(--neg); }
  }
}

.adr-pill {
  border: 1px solid var(--border-strong);
  background: var(--surface);
  color: var(--foreground);
  border-radius: 999px;
  padding: 0.2rem 0.6rem;
  font-size: 0.78rem;
  font-weight: 500;
  cursor: pointer;

  &--active {
    background: var(--accent-soft);
    border-color: var(--accent-strong);
    color: var(--accent-text);
  }
}

.adr-form {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  margin-top: 0.75rem;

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

  &__textarea {
    width: 100%;
    padding: 0.45rem 0.6rem;
    border-radius: 8px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--foreground);
    font-family: var(--font-mono, monospace);
    font-size: 0.82rem;
  }

  &__actions {
    display: flex;
    gap: 0.5rem;
  }
}

.adr-list {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.adr-card {
  &__row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    cursor: pointer;
  }

  &__main {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.45rem;
  }

  &__code {
    font-family: var(--font-mono, monospace);
    font-weight: 700;
    font-size: 0.82rem;
    color: var(--accent-text);
  }

  &__meta {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.82rem;
    color: var(--muted);
  }

  &__body {
    margin-top: 0.75rem;
    padding-top: 0.75rem;
    border-top: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    gap: 0.6rem;

    h4 {
      margin: 0 0 0.2rem;
      font-size: 0.78rem;
      text-transform: uppercase;
      color: var(--muted);
    }
  }

  &__md {
    margin: 0;
    white-space: pre-wrap;
    font-family: inherit;
    font-size: 0.875rem;
  }
}
</style>
