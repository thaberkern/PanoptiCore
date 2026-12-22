<script setup lang="ts">
import { computed } from "vue";
import { HInput } from "@/components/ui";
import type {
  AttributeAssignmentDTO,
  AttributeDefinitionDTO,
  AttributeSetDTO,
} from "@/api/client";

const props = defineProps<{
  metaType: string;
  elementTypeId?: string;
  definitions: AttributeDefinitionDTO[];
  attributeSets?: AttributeSetDTO[];
  modelValue: Record<string, unknown>;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: Record<string, unknown>];
}>();

interface BoundField {
  def: AttributeDefinitionDTO;
  assignment: AttributeAssignmentDTO;
}

const groupedFields = computed(() => {
  const defById = new Map<string, AttributeDefinitionDTO>();
  for (const d of props.definitions) defById.set(d.id, d);

  const merged = new Map<string, BoundField>();

  // 1. Direct assignments on metaType
  for (const def of props.definitions) {
    const assignment = def.assignments.find((a) => a.meta_type_key === props.metaType);
    if (assignment) {
      merged.set(def.id, { def, assignment: { ...assignment } });
    }
  }

  // 2. Attribute Sets bound to base metaType or specific elementTypeId
  for (const set of props.attributeSets ?? []) {
    const applies = set.bindings.some(
      (b) =>
        (b.meta_type_key && b.meta_type_key === props.metaType) ||
        (b.element_type_id && props.elementTypeId && b.element_type_id === props.elementTypeId),
    );
    if (!applies) continue;

    for (const item of set.items) {
      const def = defById.get(item.attribute_id);
      if (!def) continue;
      const existing = merged.get(def.id);
      if (existing) {
        existing.assignment.is_required = existing.assignment.is_required || item.is_required;
      } else {
        merged.set(def.id, {
          def,
          assignment: {
            meta_type_key: props.metaType,
            is_required: item.is_required,
            section: set.label,
            sort_order: item.sort_order,
          },
        });
      }
    }
  }

  const list = Array.from(merged.values());
  list.sort((a, b) => a.assignment.sort_order - b.assignment.sort_order || a.def.label.localeCompare(b.def.label));

  const sections = new Map<string, BoundField[]>();
  for (const item of list) {
    const sec = item.assignment.section || "General";
    const arr = sections.get(sec) ?? [];
    arr.push(item);
    sections.set(sec, arr);
  }
  return Array.from(sections.entries());
});

function updateField(key: string, val: unknown) {
  emit("update:modelValue", { ...props.modelValue, [key]: val });
}

function toggleMultiSelect(key: string, optVal: string, checked: boolean) {
  const current = Array.isArray(props.modelValue[key]) ? [...(props.modelValue[key] as string[])] : [];
  const next = checked
    ? Array.from(new Set([...current, optVal]))
    : current.filter((v) => v !== optVal);
  updateField(key, next);
}

function isMultiChecked(key: string, optVal: string): boolean {
  return Array.isArray(props.modelValue[key]) && (props.modelValue[key] as string[]).includes(optVal);
}
</script>

<template>
  <div v-if="groupedFields.length > 0" class="dyn-attrs">
    <div v-for="[sectionName, fields] in groupedFields" :key="sectionName" class="dyn-attrs__section">
      <h3 class="dyn-attrs__section-title">{{ sectionName }}</h3>
      <div class="dyn-attrs__grid">
        <div v-for="{ def, assignment } in fields" :key="def.id" class="dyn-attrs__field">
          <!-- Text / URL -->
          <HInput
            v-if="def.field_type === 'text' || def.field_type === 'url'"
            :model-value="String(modelValue[def.key] ?? '')"
            :label="def.label"
            :type="def.field_type === 'url' ? 'url' : 'text'"
            :required="assignment.is_required"
            :hint="def.description || undefined"
            @update:model-value="updateField(def.key, $event)"
          />

          <!-- Number / Date -->
          <label v-else-if="def.field_type === 'number' || def.field_type === 'date'" class="dyn-attrs__native-label">
            <span>
              {{ def.label }}
              <strong v-if="assignment.is_required" class="dyn-attrs__req">*</strong>
            </span>
            <input
              :type="def.field_type"
              :value="modelValue[def.key] ?? ''"
              :required="assignment.is_required"
             
              @input="
                updateField(
                  def.key,
                  def.field_type === 'number'
                    ? Number(($event.target as HTMLInputElement).value)
                    : ($event.target as HTMLInputElement).value,
                )
              "
            />
          </label>

          <!-- Textarea -->
          <label v-else-if="def.field_type === 'textarea'" class="dyn-attrs__native-label">
            <span>
              {{ def.label }}
              <strong v-if="assignment.is_required" class="dyn-attrs__req">*</strong>
            </span>
            <textarea
              :value="String(modelValue[def.key] ?? '')"
              :required="assignment.is_required"
              rows="3"
             
              @input="updateField(def.key, ($event.target as HTMLTextAreaElement).value)"
            />
          </label>

          <!-- Select dropdown -->
          <label v-else-if="def.field_type === 'select'" class="dyn-attrs__native-label">
            <span>
              {{ def.label }}
              <strong v-if="assignment.is_required" class="dyn-attrs__req">*</strong>
            </span>
            <select
              :value="String(modelValue[def.key] ?? '')"
              :required="assignment.is_required"
             
              @change="updateField(def.key, ($event.target as HTMLSelectElement).value)"
            >
              <option value="">—</option>
              <option v-for="opt in def.options" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </option>
            </select>
          </label>

          <!-- Radio group -->
          <fieldset v-else-if="def.field_type === 'radio'" class="dyn-attrs__fieldset">
            <legend>
              {{ def.label }}
              <strong v-if="assignment.is_required" class="dyn-attrs__req">*</strong>
            </legend>
            <div class="dyn-attrs__options-row">
              <label v-for="opt in def.options" :key="opt.value" class="dyn-attrs__check-label">
                <input
                  type="radio"
                  :name="`attr-${def.key}`"
                  :value="opt.value"
                  :checked="modelValue[def.key] === opt.value"
                  :required="assignment.is_required"
                  @change="updateField(def.key, opt.value)"
                />
                <span>{{ opt.label }}</span>
              </label>
            </div>
          </fieldset>

          <!-- Multi-select checkboxes -->
          <fieldset v-else-if="def.field_type === 'multiselect'" class="dyn-attrs__fieldset">
            <legend>
              {{ def.label }}
              <strong v-if="assignment.is_required" class="dyn-attrs__req">*</strong>
            </legend>
            <div class="dyn-attrs__options-row">
              <label v-for="opt in def.options" :key="opt.value" class="dyn-attrs__check-label">
                <input
                  type="checkbox"
                  :checked="isMultiChecked(def.key, opt.value)"
                  @change="toggleMultiSelect(def.key, opt.value, ($event.target as HTMLInputElement).checked)"
                />
                <span>{{ opt.label }}</span>
              </label>
            </div>
          </fieldset>

          <!-- Single checkbox -->
          <label v-else-if="def.field_type === 'checkbox'" class="dyn-attrs__check-label dyn-attrs__check-single">
            <input
              type="checkbox"
              :checked="Boolean(modelValue[def.key])"
              @change="updateField(def.key, ($event.target as HTMLInputElement).checked)"
            />
            <span>
              {{ def.label }}
              <strong v-if="assignment.is_required" class="dyn-attrs__req">*</strong>
            </span>
          </label>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.dyn-attrs {
  display: flex;
  flex-direction: column;
  gap: 1.1rem;
  padding-top: 1rem;
  border-top: 1px solid var(--border);

  &__section-title {
    margin: 0 0 0.6rem;
    font-size: 0.7rem;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--muted);
  }

  &__grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(15rem, 1fr));
    gap: 0.9rem 1rem;
    align-items: start;
  }

  &__field {
    min-width: 0;
  }

  &__native-label {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;

    > span {
      font-size: 0.8rem;
      font-weight: 500;
      color: var(--foreground);
    }

    :where(input, select, textarea) {
      width: 100%;
    }
  }

  &__fieldset {
    border: none;
    padding: 0;
    margin: 0;
    min-width: 0;

    legend {
      padding: 0;
      margin-bottom: 0.35rem;
      font-size: 0.8rem;
      font-weight: 500;
      color: var(--foreground);
    }
  }

  &__options-row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }

  &__check-label {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    font-size: 0.85rem;
    cursor: pointer;

    .dyn-attrs__options-row & {
      padding: 0.35rem 0.7rem;
      border: 1px solid var(--border-strong);
      border-radius: var(--pc-radius);
      background: var(--surface);
      transition: border-color 0.15s, background-color 0.15s;

      &:has(input:checked) {
        border-color: color-mix(in srgb, var(--accent-strong) 55%, transparent);
        background: var(--accent-soft);
        color: var(--accent-text);
      }

      &:hover {
        background: var(--hover);
      }
    }
  }

  &__check-single {
    min-height: var(--pc-control-h);
    margin-top: 1.4rem;
  }

  &__req {
    color: var(--neg-text);
  }
}
</style>
