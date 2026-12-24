<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import type { useLandscape } from "@/composables/useLandscape";
import { formatDate } from "@/utils/format";
import { addDays, today } from "@/utils/roadmap";

/** Chooses the date of a map or diagram and lists what differs from today. */
const props = defineProps<{ landscape: ReturnType<typeof useLandscape> }>();
const { t, locale } = useI18n();
const { selection, isPlanned, changes, scenarioName, select } = props.landscape;
const tomorrow = addDays(today(), 1);

function onDate(event: Event) {
  const input = event.target as HTMLInputElement;
  // While a year is typed, the date is not valid yet.
  if (input.value === "" || input.value >= tomorrow) select({ ...selection.value, at: input.value });
}
</script>

<template>
  <section class="landscape-bar" :class="{ 'is-planned': isPlanned }">
    <label class="landscape-bar__date">
      <span>{{ t("roadmap.landscape.label") }}</span>
      <input type="date" class="pc-input" :min="tomorrow" :value="selection.at ?? changes?.at ?? ''" @change="onDate" />
    </label>
    <span v-if="!isPlanned" class="pc-badge">{{ t("roadmap.landscape.today") }}</span>
    <template v-else>
      <RouterLink v-if="selection.scenario && scenarioName" :to="`/scenarios/${selection.scenario}`" class="pc-name-link">
        {{ t("roadmap.landscape.scenario", { name: scenarioName }) }}
      </RouterLink>
      <template v-if="changes">
        <details v-for="kind in (['added', 'changed', 'retired'] as const)" :key="kind" class="landscape-bar__changes" :class="`is-${kind}`">
          <summary>{{ t(`roadmap.landscape.${kind}`, { count: changes[kind].length }) }}</summary>
          <ul v-if="changes[kind].length > 0">
            <li v-for="a in changes[kind]" :key="a.id">
              <RouterLink v-if="!a.id.startsWith('draft:')" :to="`/inventory/${a.id}`" class="pc-name-link">{{ a.name }}</RouterLink>
              <template v-else>{{ a.name }}</template>
              <small class="pc-muted">{{ a.type }}</small>
            </li>
          </ul>
        </details>
        <span class="pc-sr-only" role="status">{{ t("roadmap.landscape.on", { date: formatDate(changes.at, locale) }) }}</span>
      </template>
      <button type="button" class="pc-chip" @click="select({})">{{ t("roadmap.landscape.reset") }}</button>
    </template>
  </section>
</template>

<style scoped lang="scss">
.landscape-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem 1rem;
  font-size: 0.875rem;

  &.is-planned {
    padding: 0.6rem 0.9rem;
    border: 1px solid var(--info);
    border-radius: var(--pc-radius-lg);
    background: var(--info-soft);
  }

  &__date {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    color: var(--muted);

    input {
      width: auto;
    }
  }

  &__changes {
    position: relative;

    summary {
      display: flex;
      align-items: center;
      gap: 0.4rem;
      cursor: pointer;
      list-style: none;

      &::before {
        width: 10px;
        height: 10px;
        border: 2px solid var(--muted);
        border-radius: 3px;
        content: "";
      }
    }

    &.is-added summary::before {
      border-color: var(--accent-strong);
      background: var(--accent-strong);
    }

    &.is-changed summary::before {
      border-color: var(--warn);
      background: var(--warn);
    }

    &.is-retired summary::before {
      border-color: var(--neg);
    }

    ul {
      position: absolute;
      z-index: 20;
      width: max-content;
      max-width: 20rem;
      max-height: 18rem;
      margin: 0.35rem 0 0;
      padding: 0.6rem 0.8rem;
      overflow-y: auto;
      border: 1px solid var(--border);
      border-radius: 10px;
      background: var(--surface);
      box-shadow: var(--pop-shadow);
      list-style: none;
    }

    li {
      padding: 0.2rem 0;
    }

    small {
      margin-left: 0.4rem;
    }
  }
}
</style>
