<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { iconEdit, iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HInput, HTable } from "@/components/ui";
import { type LocationDTO, orgApi, type OrgListKind, type OrgRoleDTO, type RefDTO } from "@/api/organization";
import { confirmDelete } from "@/composables/confirmDelete";
import { vModalEscape } from "@/composables/vModalEscape";
import { COUNTRY_CODES, countryName } from "@/organization/countries";
import { orgError } from "@/organization/errors";
import { useAuthStore } from "@/stores/auth";

/** Admin list for employee tags, locations or organization roles. */
const props = defineProps<{ kind: OrgListKind }>();

type Entry = RefDTO & Partial<LocationDTO & OrgRoleDTO> & { employees?: number };

const { t, locale } = useI18n();
const authStore = useAuthStore();
const entries = ref<Entry[]>([]);
const loading = ref(true);
const status = ref("");
const error = ref("");

const isOpen = ref(false);
const editingId = ref("");
const name = ref("");
const city = ref("");
const country = ref("");
const sortOrder = ref("");
const saving = ref(false);
const formError = ref("");

const countries = computed(() =>
  COUNTRY_CODES.map((code) => ({ code, label: countryName(code, locale.value) })).sort((a, b) =>
    a.label.localeCompare(b.label, locale.value),
  ),
);

async function load() {
  if (!authStore.accessToken) return;
  const kind = props.kind;
  loading.value = true;
  try {
    const page = await orgApi.list(authStore.accessToken, kind);
    if (kind === props.kind) entries.value = page.items;
  } catch (err) {
    error.value = orgError(err);
  } finally {
    loading.value = false;
  }
}
onMounted(load);
watch(
  () => props.kind,
  () => {
    entries.value = [];
    status.value = error.value = "";
    isOpen.value = false;
    void load();
  },
);

function open(entry: Entry | null) {
  editingId.value = entry?.id ?? "";
  name.value = entry?.name ?? "";
  city.value = entry?.city ?? "";
  country.value = entry?.country_code ?? "";
  const last = Math.max(0, ...entries.value.map((x) => x.sort_order ?? 0));
  sortOrder.value = String(entry?.sort_order ?? last + 10);
  status.value = error.value = formError.value = "";
  isOpen.value = true;
}
defineExpose({ openCreate: () => open(null) });

async function save() {
  if (!authStore.accessToken || saving.value) return;
  saving.value = true;
  formError.value = "";
  const payload = {
    name: name.value.trim(),
    ...(props.kind === "locations" ? { city: city.value.trim(), country_code: country.value } : {}),
    ...(props.kind === "roles" ? { sort_order: Math.trunc(Number(sortOrder.value)) || 0 } : {}),
  };
  try {
    await orgApi.saveEntry(authStore.accessToken, props.kind, editingId.value, payload);
    isOpen.value = false;
    status.value = t("org.savedEntry", { name: payload.name });
    await load();
  } catch (err) {
    formError.value = orgError(err);
  } finally {
    saving.value = false;
  }
}

async function remove(entry: Entry) {
  status.value = error.value = "";
  if (entry.employees) {
    error.value = t("org.inUse", { name: entry.name, count: entry.employees }, entry.employees);
    return;
  }
  if (!(await confirmDelete(entry.name)) || !authStore.accessToken) return;
  try {
    await orgApi.deleteEntry(authStore.accessToken, props.kind, entry.id);
    status.value = t("org.deletedEntry", { name: entry.name });
  } catch (err) {
    error.value = orgError(err);
  }
  await load();
}
</script>

<template>
  <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
  <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
  <HTable :is-empty="entries.length === 0 && !loading">
    <template #head>
      <tr>
        <th>{{ t("org.entryName") }}</th>
        <template v-if="kind === 'locations'">
          <th>{{ t("org.city") }}</th>
          <th>{{ t("org.country") }}</th>
        </template>
        <th v-if="kind === 'roles'">{{ t("org.sortOrder") }}</th>
        <th>{{ t("org.tabEmployees") }}</th>
        <th><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
      </tr>
    </template>
    <tr v-for="entry in entries" :key="entry.id">
      <td><strong>{{ entry.name }}</strong></td>
      <template v-if="kind === 'locations'">
        <td>{{ entry.city || "—" }}</td>
        <td>{{ countryName(entry.country_code ?? "", locale) }}</td>
      </template>
      <td v-if="kind === 'roles'">{{ entry.sort_order }}</td>
      <td>{{ entry.employees }}</td>
      <td class="pc-row-actions">
        <HIconButton :icon="iconEdit" :label="t('common.edit')" @click="open(entry)" />
        <HIconButton :icon="iconTrash" :label="t('common.delete')" tone="danger" @click="remove(entry)" />
      </td>
    </tr>
    <template #empty>
      <p class="pc-empty pc-empty__text">{{ t(`org.empty.${kind}`) }}</p>
    </template>
  </HTable>

  <div v-if="isOpen" class="pc-modal-backdrop" @click.self="isOpen = false">
    <form v-modal-escape="() => (isOpen = false)" class="pc-modal" role="dialog" aria-modal="true" aria-labelledby="org-entry-title" @submit.prevent="save">
      <div class="pc-modal__head">
        <h2 id="org-entry-title" class="pc-modal__title">{{ t(`org.${editingId ? "editEntry" : "newEntry"}.${kind}`) }}</h2>
      </div>
      <HInput v-model="name" :label="t('org.entryName')" :hint="t(`org.entryHint.${kind}`)" maxlength="200" required />
      <template v-if="kind === 'locations'">
        <HInput v-model="city" :label="t('org.city')" maxlength="200" />
        <label class="pc-field">
          <span>{{ t("org.country") }}</span>
          <select v-model="country" required>
            <option value="" disabled>{{ t("org.chooseCountry") }}</option>
            <option v-for="c in countries" :key="c.code" :value="c.code">{{ c.label }}</option>
          </select>
        </label>
      </template>
      <HInput v-if="kind === 'roles'" v-model="sortOrder" :label="t('org.sortOrder')" :hint="t('org.sortOrderHint')" type="number" step="1" />
      <p v-if="formError" class="pc-alert pc-alert--err" role="alert">{{ formError }}</p>
      <div class="pc-form-actions">
        <HButton :label="t('common.cancel')" variant="secondary" @click="isOpen = false" />
        <HButton :label="t('common.save')" type="submit" :loading="saving" />
      </div>
    </form>
  </div>
</template>
