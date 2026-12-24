<script setup lang="ts">
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";
import type { PlannedChangeDTO, RoadmapItemDTO } from "@/api/roadmap";
import { escapeXml, resolveCssColor } from "@/arm/exportSvg";
import { formatDate } from "@/utils/format";
import {
  AXIS_HEIGHT,
  diamond,
  GROUP_HEIGHT,
  type ItemGroup,
  layoutTimeline,
  LIFECYCLE_KEYS,
  PHASE_STYLE,
  ROW_HEIGHT,
  type TimelineRow,
  type Zoom,
} from "@/utils/roadmap";

/** Lifecycle phases and planned changes over time. The same data is available as a table. */
const props = defineProps<{ groups: ItemGroup[]; today: string; zoom: Zoom; hideNames?: boolean }>();
const { t, locale } = useI18n();
const NAMES_WIDTH = 240;

const layout = computed(() => layoutTimeline(props.groups, props.today, props.zoom));
const drawing = useTemplateRef("drawing");
const scroller = useTemplateRef("scroller");
const tip = ref<{ x: number; y: number; title: string; lines: string[] } | null>(null);
const day = (value: string) => formatDate(value, locale.value);

/** Today starts in the left third. */
async function showToday() {
  await nextTick();
  if (scroller.value) scroller.value.scrollLeft = layout.value.todayX - scroller.value.clientWidth / 3;
}
onMounted(showToday);
watch(() => props.zoom, showToday);

function period(bar: TimelineRow["bars"][number]): string {
  return [bar.from && t("roadmap.from", { date: day(bar.from) }), bar.to && t("roadmap.until", { date: day(bar.to) })].filter(Boolean).join(" ");
}
function changeText(change: PlannedChangeDTO): string[] {
  return [
    `${t(`roadmap.kind.${change.kind}`)} · ${day(change.effective_date)}`,
    ...(change.successors.length > 0 ? [`→ ${change.successors.map((s) => s.name).join(", ")}`] : []),
    ...(change.initiative ? [change.initiative.name] : []),
    ...(change.overdue ? [t("roadmap.overdue")] : []),
  ];
}
function showTip(event: MouseEvent, title: string, lines: string[]) {
  tip.value = { x: Math.min(event.clientX + 12, window.innerWidth - 270), y: event.clientY + 14, title, lines: lines.filter(Boolean) };
}
function warnings(item: RoadmapItemDTO): string {
  return [
    item.deviation && t("roadmap.deviation", { phase: t(`lifecycle.${item.deviation.phase}`), date: day(item.deviation.since) }),
    item.conflicts > 0 && t("roadmap.conflictCount", { count: item.conflicts }, item.conflicts),
  ]
    .filter(Boolean)
    .join(" · ");
}

/** The drawing with names and resolved colors, readable without the stylesheet of the app. */
function toSvg(): string {
  const { width, height, rows, heads } = layout.value;
  const text = (y: number, value: string, bold: boolean) =>
    `<text x="12" y="${y}" font-size="12"${bold ? ' font-weight="600"' : ""} fill="var(--foreground)">${escapeXml(value.length > 34 ? `${value.slice(0, 33)}…` : value)}</text>`;
  const names = [
    ...heads.map((h) => text(h.y + GROUP_HEIGHT / 2 + 4, h.name, true)),
    ...rows.map((r) => text(r.y + ROW_HEIGHT / 2 + 4, r.item.name, false)),
  ].join("");
  const body = new XMLSerializer().serializeToString(drawing.value!).replace(/ data-v-[0-9a-f]+=""/g, "");
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width + NAMES_WIDTH}" height="${height}" font-family="Geist, system-ui, sans-serif"><rect width="100%" height="100%" fill="var(--surface)"/>${names}<svg x="${NAMES_WIDTH}" ${body.slice(5)}</svg>`;
  return svg.replace(/(fill|stroke)="(var\([^"]+\))"/g, (_, name: string, value: string) => {
    const { color, opacity } = resolveCssColor(value);
    return `${name}="${color}"${opacity < 1 ? ` ${name}-opacity="${opacity}"` : ""}`;
  });
}
defineExpose({ toSvg });
</script>

<template>
  <figure class="timeline">
    <div class="timeline__frame" :class="{ 'is-bare': hideNames }">
      <div v-if="!hideNames" class="timeline__names" :style="{ height: `${layout.height}px` }">
        <strong v-for="head in layout.heads" :key="head.id" class="timeline__head" :style="{ top: `${head.y}px`, height: `${GROUP_HEIGHT}px` }">
          <span>{{ head.name }}</span> <span class="pc-muted">{{ head.count }}</span>
        </strong>
        <div v-for="row in layout.rows" :key="row.key" class="timeline__name" :style="{ top: `${row.y}px`, height: `${ROW_HEIGHT}px` }">
          <RouterLink :to="{ path: `/inventory/${row.item.id}`, query: { tab: 'roadmap' } }" class="pc-name-link" :title="row.item.name">
            {{ row.item.name }}
          </RouterLink>
          <span v-if="warnings(row.item)" class="timeline__warn" :title="warnings(row.item)" role="img" :aria-label="warnings(row.item)">!</span>
        </div>
      </div>
      <div ref="scroller" class="timeline__scroll" tabindex="0" :aria-label="t('roadmap.timeline')">
        <svg
          ref="drawing"
          xmlns="http://www.w3.org/2000/svg"
          :width="layout.width"
          :height="layout.height"
          role="img"
          :aria-label="t('roadmap.timeline')"
          @mouseleave="tip = null"
        >
          <g v-for="tick in layout.ticks" :key="tick.x">
            <line :x1="tick.x" :x2="tick.x" :y1="tick.strong ? 0 : 22" :y2="layout.height" :stroke="tick.strong ? 'var(--border)' : 'var(--border-subtle)'" />
            <text :x="tick.x + 6" :y="tick.strong ? 16 : 33" :font-size="tick.strong ? 12 : 10" :font-weight="tick.strong ? 600 : 400" fill="var(--muted)">{{ tick.label }}</text>
          </g>
          <rect v-for="head in layout.heads" :key="head.id" x="0" :y="head.y" :width="layout.width" :height="GROUP_HEIGHT" fill="var(--surface-2)" />
          <g v-for="row in layout.rows" :key="row.key">
            <g
              v-for="bar in row.bars"
              :key="bar.x"
              @mousemove="showTip($event, row.item.name, [t(`lifecycle.${bar.phase}`), period(bar)])"
              @mouseleave="tip = null"
            >
              <!-- The end of life is a line, so the bars show how long an asset is in use. -->
              <rect v-if="bar.phase === 'EndOfLife'" :x="bar.x + 1" :y="row.y + ROW_HEIGHT / 2 - 1" :width="Math.max(2, Math.min(bar.width - 2, 48))" height="2" fill="var(--neg)" />
              <rect
                v-else
                :x="bar.x + 1.5"
                :y="row.y + 7"
                :width="Math.max(2, bar.width - 3)"
                :height="ROW_HEIGHT - 14"
                rx="4"
                :fill="PHASE_STYLE[bar.phase].fill"
                :stroke="PHASE_STYLE[bar.phase].stroke"
                :stroke-dasharray="PHASE_STYLE[bar.phase].dash"
              />
              <text
                v-if="bar.phase !== 'EndOfLife' && bar.width > 96"
                :x="Math.max(bar.x, 0) + 12"
                :y="row.y + ROW_HEIGHT / 2 + 4"
                font-size="11"
                :fill="PHASE_STYLE[bar.phase].text"
              >
                {{ t(`lifecycle.${bar.phase}`) }}
              </text>
            </g>
          </g>
          <line :x1="layout.todayX" :x2="layout.todayX" :y1="AXIS_HEIGHT - 6" :y2="layout.height" stroke="var(--foreground)" stroke-width="1.5" />
          <text :x="layout.todayX + 5" :y="AXIS_HEIGHT - 6" font-size="10" font-weight="600" fill="var(--foreground)">{{ t("roadmap.today") }}</text>
          <path v-for="link in layout.links" :key="link.key" :d="link.path" fill="none" stroke="var(--foreground)" stroke-width="1.5" />
          <template v-for="row in layout.rows" :key="row.key">
            <path
              v-for="marker in row.markers"
              :key="marker.change.id"
              :d="diamond(marker.x, row.y + ROW_HEIGHT / 2)"
              :fill="marker.change.overdue ? 'var(--neg)' : 'var(--foreground)'"
              stroke="var(--surface)"
              stroke-width="2"
              @mousemove="showTip($event, row.item.name, changeText(marker.change))"
              @mouseleave="tip = null"
            />
          </template>
        </svg>
      </div>
    </div>
    <figcaption class="timeline__legend">
      <span v-for="{ phase } in LIFECYCLE_KEYS" :key="phase">
        <svg width="22" height="12" aria-hidden="true">
          <rect v-if="phase === 'EndOfLife'" y="5" width="22" height="2" fill="var(--neg)" />
          <rect v-else x="1" y="1" width="20" height="10" rx="3" :fill="PHASE_STYLE[phase].fill" :stroke="PHASE_STYLE[phase].stroke" :stroke-dasharray="PHASE_STYLE[phase].dash" />
        </svg>
        {{ t(`lifecycle.${phase}`) }}
      </span>
      <span>
        <svg width="14" height="14" aria-hidden="true"><path :d="diamond(7, 7)" fill="var(--foreground)" /></svg>
        {{ t("roadmap.changes") }}
      </span>
    </figcaption>
    <div v-if="tip" class="timeline__tip" :style="{ left: `${tip.x}px`, top: `${tip.y}px` }">
      <strong>{{ tip.title }}</strong>
      <span v-for="line in tip.lines" :key="line">{{ line }}</span>
    </div>
  </figure>
</template>

<style scoped lang="scss">
.timeline {
  min-width: 0;
  margin: 0;

  &__frame {
    display: grid;
    grid-template-columns: 240px minmax(0, 1fr);
    border: 1px solid var(--border);
    border-radius: var(--pc-radius-lg);
    background: var(--surface);
    overflow: hidden;

    &.is-bare {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  &__names {
    position: relative;
    border-right: 1px solid var(--border);
  }

  &__head,
  &__name {
    position: absolute;
    right: 0;
    left: 0;
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0 0.75rem;
    font-size: 0.8125rem;

    > :first-child {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  }

  &__head {
    background: var(--surface-2);
    font-weight: 600;
  }

  &__warn {
    display: inline-grid;
    flex: none;
    place-items: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    background: var(--warn-soft);
    color: var(--warn-text);
    font-size: 0.7rem;
    font-weight: 700;
    cursor: help;
  }

  &__scroll {
    overflow-x: auto;

    svg {
      display: block;
      max-width: none;
    }
  }

  &__legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem 1.1rem;
    margin-top: 0.6rem;
    color: var(--muted);
    font-size: 0.78rem;

    span {
      display: inline-flex;
      align-items: center;
      gap: 0.4rem;
    }
  }

  &__tip {
    position: fixed;
    z-index: 60;
    display: grid;
    gap: 0.1rem;
    max-width: 250px;
    padding: 0.5rem 0.7rem;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface);
    box-shadow: var(--pop-shadow);
    font-size: 0.78rem;
    pointer-events: none;
  }
}
</style>
