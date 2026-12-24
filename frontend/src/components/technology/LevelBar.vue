<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import type { TechLevelsDTO } from "@/api/technology";

/** Applications per level as one bar. The numbers are always given as text. */
const props = defineProps<{ levels: TechLevelsDTO }>();
const { t } = useI18n();

const parts = computed(() =>
  (["high", "medium", "low", "unknown", "none"] as const)
    .map((key) => ({ key, label: t(`tech.level.${key}`), count: props.levels[key] }))
    .filter((part) => part.count > 0),
);
</script>

<template>
  <div class="level-bar">
    <div class="level-bar__track" aria-hidden="true">
      <span v-for="part in parts" :key="part.key" :class="`level-bar__part level-bar__part--${part.key}`" :style="{ flexGrow: part.count }" />
    </div>
    <ul class="level-bar__legend">
      <li v-for="part in parts" :key="part.key">
        <span :class="`level-bar__dot level-bar__part--${part.key}`" aria-hidden="true" />{{ part.label }} <strong>{{ part.count }}</strong>
      </li>
    </ul>
  </div>
</template>

<style scoped lang="scss">
.level-bar {
  display: grid;
  gap: 0.4rem;

  &__track {
    display: flex;
    gap: 2px;
    height: 0.6rem;
    border-radius: 999px;
    background: var(--surface-2);
    overflow: hidden;
  }

  &__part {
    min-width: 3px;

    &--high {
      background: var(--neg);
    }

    &--medium {
      background: var(--warn);
    }

    &--low {
      background: var(--accent);
    }

    &--unknown {
      background: var(--muted);
    }

    &--none {
      background: var(--border-strong);
    }
  }

  &__legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 0.9rem;
    margin: 0;
    padding: 0;
    list-style: none;
    color: var(--muted);
    font-size: 0.8rem;

    strong {
      color: var(--foreground);
      font-weight: 600;
    }
  }

  &__dot {
    display: inline-block;
    width: 0.55rem;
    height: 0.55rem;
    margin-right: 0.35rem;
    border-radius: 50%;
  }
}
</style>
