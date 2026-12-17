<script setup lang="ts">
import { OnyxInput } from "sit-onyx";
import { computed } from "vue";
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
          <OnyxInput
            v-if="def.field_type === 'text' || def.field_type === 'url'"
            :model-value="String(modelValue[def.key] ?? '')"
            :label="def.label"
            :type="def.field_type === 'url' ? 'url' : 'text'"
            :required="assignment.is_required"
            :message="def.description || undefined"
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
              class="dyn-attrs__native-input"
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
              class="dyn-attrs__native-textarea"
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
              class="dyn-attrs__native-input"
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
  gap: var(--onyx-spacing-md);
  padding-top: var(--onyx-spacing-sm);
  border-top: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);

  &__section-title {
    margin: 0 0 var(--onyx-spacing-xs);
    font-size: 0.9rem;
    color: var(--onyx-color-text-icons-neutral-medium);
  }

  &__grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(15rem, 1fr));
    gap: var(--onyx-spacing-md);
  }

  &__native-label {
    display: flex;
    flex-direction: column;
    gap: var(--onyx-spacing-3xs);
    font-size: 0.875rem;
  }

  &__native-input {
    height: 2.5rem;
    padding: 0 var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &__native-textarea {
    padding: var(--onyx-spacing-xs) var(--onyx-spacing-sm);
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    background: var(--onyx-color-base-background-blank);
    color: var(--onyx-color-text-icons-neutral-intense);
  }

  &__fieldset {
    border: var(--onyx-1px-in-rem) solid var(--onyx-color-component-border-neutral);
    border-radius: var(--onyx-radius-sm);
    padding: var(--onyx-spacing-xs) var(--onyx-spacing-sm);
    margin: 0;
    font-size: 0.875rem;
  }

  &__options-row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--onyx-spacing-sm);
    margin-top: var(--onyx-spacing-3xs);
  }

  &__check-label {
    display: inline-flex;
    align-items: center;
    gap: var(--onyx-spacing-2xs);
    font-size: 0.875rem;
    cursor: pointer;
  }

  &__check-single {
    height: 2.5rem;
  }

  &__req {
    color: var(--onyx-color-text-icons-danger-intense);
  }
}
</style>
