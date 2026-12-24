<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { technologyApi, type TechCycleDTO, type TechProductDTO } from "@/api/technology";
import { iconTrash } from "@/assets/icons";
import { HButton, HIconButton, HInput } from "@/components/ui";
import { confirmDelete } from "@/composables/confirmDelete";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";
import { supportText } from "@/utils/technology";

/** Creates an own technology, or sets own support dates for one of the catalog. */
const props = defineProps<{ product: TechProductDTO | null }>();
const emit = defineEmits<{ close: []; saved: [name: string]; deleted: [name: string] }>();

const { t } = useI18n();
const { busy, error, run } = useAction();

const KINDS = ["", "supported", "ended", "date"] as const;
interface DateEdit {
  kind: (typeof KINDS)[number];
  day: string;
}
interface Row {
  cycle: string;
  security: DateEdit;
  extended: DateEdit;
  note: string;
}

const name = ref(props.product?.name ?? "");
const vendor = ref(props.product?.vendor ?? "");
const aliases = ref(props.product?.aliases.join(", ") ?? "");
const rows = ref<Row[]>([]);
const catalogCycles = ref<TechCycleDTO[]>([]);
const hadOwnDates = ref(false);
const isOwn = computed(() => props.product === null || props.product.source === "custom");

function toEdit(value: string): DateEdit {
  return value === "" || value === "supported" || value === "ended" ? { kind: value, day: "" } : { kind: "date", day: value };
}
const fromEdit = (edit: DateEdit) => (edit.kind === "date" ? edit.day : edit.kind);

function addRow() {
  rows.value.push({ cycle: "", security: { kind: "date", day: "" }, extended: { kind: "", day: "" }, note: "" });
}
function catalogDate(cycle: string) {
  const found = catalogCycles.value.find((c) => c.cycle === cycle.trim());
  return found ? t("tech.catalogValue", { value: supportText(found.security_support) }) : undefined;
}

onMounted(async () => {
  const product = props.product;
  if (product) {
    await run(async (token) => {
      const page = await technologyApi.catalog(token, { q: product.name, limit: 200 });
      const cycles = page.items.find((p) => p.id === product.id)?.cycles ?? [];
      catalogCycles.value = cycles.filter((c) => c.source === "catalog");
      rows.value = cycles
        .filter((c) => c.source === "custom")
        .map((c) => ({ cycle: c.cycle, security: toEdit(c.security_support), extended: toEdit(c.extended_support), note: c.note }));
      hadOwnDates.value = rows.value.length > 0;
    });
  }
  if (rows.value.length === 0) addRow();
});

async function save() {
  const ok = await run((token) =>
    technologyApi.saveCustom(token, props.product?.id ?? "", {
      ...(isOwn.value && { name: name.value, vendor: vendor.value, aliases: aliases.value.split(",") }),
      cycles: rows.value
        .filter((row) => row.cycle.trim())
        .map((row) => ({
          cycle: row.cycle,
          security_support: fromEdit(row.security),
          extended_support: fromEdit(row.extended),
          note: row.note,
        })),
    }),
  );
  if (ok) emit("saved", name.value);
}

async function remove() {
  const product = props.product;
  if (!product || !(await confirmDelete(product.name))) return;
  if (await run((token) => technologyApi.deleteCustom(token, product.id))) emit("deleted", product.name);
}
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('close')">
    <form
      v-modal-escape="() => emit('close')"
      class="pc-modal pc-modal--wide"
      role="dialog"
      aria-modal="true"
      aria-labelledby="own-tech-title"
      @submit.prevent="save"
    >
      <div class="pc-modal__head">
        <h2 id="own-tech-title" class="pc-modal__title">
          {{ product ? t("tech.ownFor", { name: product.name }) : t("tech.newOwn") }}
        </h2>
      </div>
      <p v-if="!isOwn" class="pc-hint">{{ t("tech.ownHint") }}</p>
      <template v-if="isOwn">
        <div class="pc-field-row">
          <HInput v-model="name" :label="t('tech.name')" maxlength="200" required />
          <HInput v-model="vendor" :label="t('tech.vendor')" maxlength="200" />
        </div>
        <HInput v-model="aliases" :label="t('tech.aliases')" :hint="t('tech.aliasesHint')" />
      </template>
      <fieldset v-for="(row, index) in rows" :key="index" class="own-row">
        <legend class="pc-sr-only">{{ t("tech.version") }} {{ row.cycle }}</legend>
        <HInput v-model="row.cycle" class="own-row__version" :label="t('tech.version')" placeholder="16" :hint="catalogDate(row.cycle)" />
        <label v-for="field in (['security', 'extended'] as const)" :key="field" class="pc-field">
          <span>{{ t(field === "security" ? "tech.supportEnd" : "tech.extendedSupport") }}</span>
          <select v-model="row[field].kind">
            <option v-for="kind in KINDS" :key="kind" :value="kind">{{ t(`tech.kind.${kind || "unknown"}`) }}</option>
          </select>
          <input
            v-if="row[field].kind === 'date'"
            v-model="row[field].day"
            type="date"
            :required="row.cycle.trim() !== ''"
            :aria-label="t(field === 'security' ? 'tech.supportEnd' : 'tech.extendedSupport')"
          />
        </label>
        <HInput v-model="row.note" :label="t('tech.note')" maxlength="500" />
        <HIconButton :icon="iconTrash" :label="t('tech.removeVersion')" tone="danger" @click="rows.splice(index, 1)" />
      </fieldset>
      <div><HButton :label="t('tech.addVersion')" variant="secondary" size="sm" @click="addRow" /></div>
      <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
      <div class="pc-form-actions">
        <HButton v-if="product && (isOwn || hadOwnDates)" class="own-delete" :label="t('common.delete')" variant="danger" @click="remove" />
        <HButton :label="t('common.cancel')" variant="secondary" @click="emit('close')" />
        <HButton :label="t('common.save')" type="submit" :loading="busy" />
      </div>
    </form>
  </div>
</template>

<style scoped lang="scss">
.own-row {
  display: grid;
  grid-template-columns: 6.5rem 1fr 1fr 1fr auto;
  align-items: start;
  gap: 0.75rem;
  margin: 0;
  padding: 0 0 0.75rem;
  border: none;
  border-bottom: 1px solid var(--border-subtle);

  > :last-child {
    margin-top: 1.4rem;
  }
}

.own-delete {
  margin-right: auto;
}

@media (max-width: 720px) {
  .own-row {
    grid-template-columns: 1fr;
  }
}
</style>
