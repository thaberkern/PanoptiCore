<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { apiClient, type MetaModel, type RelationDTO } from "@/api/client";
import { type AssetDTO, type ChangeInput, type ChangeKind, type PlannedChangeDTO, roadmapApi } from "@/api/roadmap";
import { buildSmartRelationOptions, getSmartRelationLabel } from "@/arm/relationLabels";
import { iconTrash } from "@/assets/icons";
import DynamicAttributesForm from "@/components/DynamicAttributesForm.vue";
import AssetPicker from "@/components/roadmap/AssetPicker.vue";
import { HButton, HIconButton, HInput } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";
import { useAuthStore } from "@/stores/auth";
import { CHANGE_KINDS, PLANNED_TYPES } from "@/utils/roadmap";

/** Plans one change in an initiative or a scenario. `drafts` are the new assets of the scenario. */
const props = defineProps<{ owner: "initiatives" | "scenarios"; ownerId: string; change: PlannedChangeDTO | null; drafts: AssetDTO[]; date?: string }>();
const emit = defineEmits<{ close: []; saved: [] }>();

const { t, locale } = useI18n();
const authStore = useAuthStore();
const { busy, error, run } = useAction();
const inScenario = props.owner === "scenarios";
const payload = props.change?.payload ?? {};

const kind = ref<ChangeKind>(props.change?.kind ?? "retire");
const isNew = ref(props.change ? props.change.draft_key !== "" && props.change.kind === "introduce" : false);
const asset = ref<AssetDTO | null>(props.change?.asset ?? null);
const assetId = ref(asset.value?.id ?? "");
const date = ref(props.change?.effective_date ?? props.date ?? "");
const description = ref(props.change?.description ?? "");
const successors = ref<AssetDTO[]>([...(props.change?.successors ?? [])]);
const successorId = ref("");
const name = ref(payload.name ?? "");
const type = ref(payload.type ?? "Application");
const elementTypeId = ref(payload.element_type_id ?? "");
const attributes = ref<Record<string, unknown>>({ ...payload.attributes });
const attributeKeys = ref(isNew.value ? [] : Object.keys(payload.attributes ?? {}));
const removed = ref<string[]>([...(payload.remove_relations ?? [])]);
const added = ref(
  (props.change?.relations ?? [])
    .filter((r) => r.action === "add")
    .map((r) => {
      const outgoing = r.source.id === props.change?.asset.id;
      return { type: r.relation_type, outgoing, other: outgoing ? r.target : r.source };
    }),
);
const optionId = ref("");
const otherId = ref("");

const meta = ref<MetaModel | null>(null);
const relations = ref<RelationDTO[]>([]);
onMounted(() => run(async (token) => (meta.value = await apiClient.getMetaModel(token))));

const definesAsset = computed(() => inScenario && kind.value === "introduce" && isNew.value);
const assetType = computed(() => (definesAsset.value ? type.value : (asset.value?.type ?? "")));
const elementTypes = computed(() => meta.value?.element_types.filter((et) => et.meta_type_key === type.value) ?? []);
watch(elementTypes, (list) => {
  if (!list.some((et) => et.id === elementTypeId.value)) elementTypeId.value = list[0]?.id ?? "";
});

/** Attributes that can be changed for the type of the asset. */
const definitions = computed(() => {
  const m = meta.value;
  if (!m) return [];
  const inSets = new Set(m.attribute_sets.filter((s) => s.bindings.some((b) => b.meta_type_key === assetType.value)).flatMap((s) => s.items.map((i) => i.attribute_id)));
  return m.attributes.filter((d) => inSets.has(d.id) || d.assignments.some((a) => a.meta_type_key === assetType.value));
});
const chosenDefinitions = computed(() => definitions.value.filter((d) => attributeKeys.value.includes(d.key)));
function addAttribute(event: Event) {
  const select = event.target as HTMLSelectElement;
  attributeKeys.value.push(select.value);
  select.value = "";
}

/** Existing relations of the asset, for removal. */
watch(
  assetId,
  async (id) => {
    relations.value = [];
    if (!authStore.accessToken || !id || id.startsWith("draft:")) return;
    try {
      const detail = await apiClient.getComponent(authStore.accessToken, id);
      if (assetId.value === id) relations.value = detail.relations;
    } catch {
      // Without the relations, everything else can still be planned.
    }
  },
  { immediate: true },
);
function relationText(r: RelationDTO): string {
  const outgoing = r.source_id === assetId.value;
  return `${getSmartRelationLabel(r.relation_type, outgoing ? "outgoing" : "incoming", locale.value)}: ${outgoing ? r.target_name : r.source_name}`;
}

const options = computed(() =>
  buildSmartRelationOptions(assetType.value, meta.value?.relation_types ?? [], locale.value).filter((o) => !o.allowedOtherTypes.includes("Initiative")),
);
const option = computed(() => options.value.find((o) => o.id === optionId.value));

function pickAsset(picked: AssetDTO | null) {
  asset.value = picked;
  successors.value = [];
  removed.value = [];
}
function addSuccessor(picked: AssetDTO | null) {
  if (picked) successors.value.push(picked);
  successorId.value = "";
}
function addRelation(picked: AssetDTO | null) {
  if (picked && option.value) added.value.push({ type: option.value.relationKey, outgoing: option.value.direction === "outgoing", other: picked });
  otherId.value = "";
}

function input(): ChangeInput {
  const own = definesAsset.value;
  const changes = own || kind.value === "change";
  const values = own
    ? Object.entries(attributes.value).filter(([, value]) => value !== "")
    : attributeKeys.value.map((key) => [key, attributes.value[key] === "" ? null : (attributes.value[key] ?? null)]);
  return {
    kind: kind.value,
    ...(!own && { component_id: assetId.value }),
    effective_date: date.value,
    description: description.value,
    successor_ids: kind.value === "replace" ? successors.value.map((s) => s.id) : [],
    payload: {
      ...(own && { name: name.value, type: type.value, element_type_id: elementTypeId.value || undefined }),
      ...(changes && { attributes: Object.fromEntries(values) }),
      ...(kind.value === "change" && { remove_relations: removed.value }),
      // An empty end stands for the asset of this change.
      ...(changes && inScenario && {
        add_relations: added.value.map((r) => ({ source_id: r.outgoing ? "" : r.other.id, target_id: r.outgoing ? r.other.id : "", relation_type: r.type })),
      }),
    },
  };
}

async function save() {
  const { change, owner, ownerId } = props;
  if (
    await run((token) =>
      change ? roadmapApi.updateChange(token, change, { ...input(), confirm: true }) : roadmapApi.addChange(token, owner, ownerId, input()),
    )
  )
    emit("saved");
}
</script>

<template>
  <div class="pc-modal-backdrop" @click.self="emit('close')">
    <form v-modal-escape="() => emit('close')" class="pc-modal pc-modal--wide" role="dialog" aria-modal="true" aria-labelledby="change-title" @submit.prevent="save">
      <div class="pc-modal__head">
        <h2 id="change-title" class="pc-modal__title">{{ t(change ? "roadmap.editChange" : "roadmap.addChange") }}</h2>
      </div>

      <div>
        <div class="pc-seg" role="group" :aria-label="t('roadmap.changes')">
          <button
            v-for="k in CHANGE_KINDS"
            :key="k"
            type="button"
            class="pc-seg__btn"
            :aria-pressed="kind === k"
            :disabled="isNew && change !== null && k !== 'introduce'"
            @click="kind = k"
          >
            {{ t(`roadmap.kind.${k}`) }}
          </button>
        </div>
        <p class="pc-hint">{{ t(`roadmap.kindHint.${kind}`) }}</p>
      </div>

      <div v-if="inScenario && kind === 'introduce' && !change" class="change__choice">
        <label class="pc-check"><input v-model="isNew" type="radio" :value="true" /> {{ t("roadmap.newAsset") }}</label>
        <label class="pc-check"><input v-model="isNew" type="radio" :value="false" /> {{ t("roadmap.existing") }}</label>
      </div>

      <template v-if="definesAsset">
        <HInput v-model="name" :label="t('roadmap.name')" maxlength="200" required />
        <div class="pc-field-row">
          <label class="pc-field">
            <span>{{ t("roadmap.type") }}</span>
            <select v-model="type">
              <option v-for="k in PLANNED_TYPES" :key="k" :value="k">{{ k }}</option>
            </select>
          </label>
          <label v-if="elementTypes.length > 0" class="pc-field">
            <span>{{ t("roadmap.elementType") }}</span>
            <select v-model="elementTypeId" required>
              <option v-for="et in elementTypes" :key="et.id" :value="et.id">{{ et.label }}</option>
            </select>
          </label>
        </div>
        <DynamicAttributesForm
          v-if="meta"
          v-model="attributes"
          :meta-type="type"
          :element-type-id="elementTypeId || undefined"
          :definitions="meta.attributes"
          :attribute-sets="meta.attribute_sets"
        />
      </template>
      <AssetPicker
        v-else
        v-model="assetId"
        :label="t('roadmap.asset')"
        :types="PLANNED_TYPES"
        :name="asset?.name"
        :extra="kind === 'introduce' ? [] : drafts"
        required
        @picked="pickAsset"
      />

      <HInput v-model="date" type="date" :label="t('roadmap.date')" required />

      <div v-if="kind === 'replace' && asset" class="change__list">
        <span class="pc-field-label">{{ t("roadmap.successors") }}</span>
        <div v-for="(s, i) in successors" :key="s.id" class="change__entry">
          <span>{{ s.name }} <small class="pc-muted">{{ s.type }}</small></span>
          <HIconButton :icon="iconTrash" :label="t('common.delete')" tone="danger" @click="successors.splice(i, 1)" />
        </div>
        <AssetPicker
          v-model="successorId"
          :label="t('roadmap.addSuccessor')"
          :types="[asset.type]"
          :extra="drafts"
          :exclude="[asset.id, ...successors.map((s) => s.id)]"
          :required="successors.length === 0"
          @picked="addSuccessor"
        />
      </div>

      <div v-if="kind === 'change' && asset" class="change__list">
        <span class="pc-field-label">{{ t("roadmap.attributes") }}</span>
        <DynamicAttributesForm v-if="meta && attributeKeys.length > 0" v-model="attributes" :meta-type="asset.type" :definitions="chosenDefinitions" :attribute-sets="meta.attribute_sets" />
        <select :aria-label="t('roadmap.addAttribute')" @change="addAttribute">
          <option value="">{{ t("roadmap.addAttribute") }}…</option>
          <option v-for="d in definitions.filter((d) => !attributeKeys.includes(d.key))" :key="d.key" :value="d.key">{{ d.label }}</option>
        </select>
        <template v-if="relations.length > 0">
          <span class="pc-field-label">{{ t("roadmap.removeRelations") }}</span>
          <label v-for="r in relations" :key="r.id" class="pc-check"><input v-model="removed" type="checkbox" :value="r.id" /> {{ relationText(r) }}</label>
        </template>
      </div>

      <div v-if="inScenario && (definesAsset || (kind === 'change' && asset))" class="change__list">
        <span class="pc-field-label">{{ t("roadmap.addRelation") }}</span>
        <div v-for="(r, i) in added" :key="i" class="change__entry">
          <span>{{ getSmartRelationLabel(r.type, r.outgoing ? "outgoing" : "incoming", locale) }}: {{ r.other.name }}</span>
          <HIconButton :icon="iconTrash" :label="t('common.delete')" tone="danger" @click="added.splice(i, 1)" />
        </div>
        <div class="pc-field-row">
          <label class="pc-field">
            <span>{{ t("roadmap.relation") }}</span>
            <select v-model="optionId">
              <option value="">—</option>
              <option v-for="o in options" :key="o.id" :value="o.id">{{ o.label }}</option>
            </select>
          </label>
          <AssetPicker v-if="option" :key="option.id" v-model="otherId" :label="t('roadmap.asset')" :types="option.allowedOtherTypes" :extra="drafts" :exclude="[assetId]" @picked="addRelation" />
        </div>
      </div>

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

<style scoped lang="scss">
.change {
  &__choice {
    display: flex;
    gap: 1.25rem;
  }

  &__list {
    display: grid;
    gap: 0.5rem;
  }

  &__entry {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0.2rem 0.3rem 0.2rem 0.7rem;
    border: 1px solid var(--border);
    border-radius: var(--pc-radius);
    font-size: 0.875rem;
  }
}
</style>
