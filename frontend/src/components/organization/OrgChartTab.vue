<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import { HButton } from "@/components/ui";
import {
  type ChartNodeDTO,
  type ChartOwnerDTO,
  type ChartTop,
  type ChartView,
  orgApi,
  type OrgChartDTO,
  type PeopleFilter,
} from "@/api/organization";
import { buildArmSvg, resolveCssColor } from "@/arm/exportSvg";
import type { Rect } from "@/arm/geometry";
import DiagramCanvas from "@/components/DiagramCanvas.vue";
import {
  type ChartLine,
  childrenByParent,
  initialExpanded,
  keepInPlace,
  layoutOrgChart,
  type OrgLayout,
  type OrgNodeData,
  visibleRows,
} from "@/organization/chartLayout";
import { countryName } from "@/organization/countries";
import { orgError } from "@/organization/errors";
import type { OrgLists } from "@/organization/useOrgLists";
import { useAuthStore } from "@/stores/auth";
import { downloadFile } from "@/utils/download";
import PeopleFilterBar from "./PeopleFilterBar.vue";

const filter = defineModel<PeopleFilter>("filter", { required: true });
const view = defineModel<ChartView>("view", { required: true });
const top = defineModel<ChartTop>("top", { required: true });
const props = defineProps<{ lists: OrgLists; revision: number }>();
const emit = defineEmits<{ open: [employeeId: string] }>();

const { t, locale } = useI18n();
const router = useRouter();
const authStore = useAuthStore();

/** The list is the better start where a chart hardly fits. */
const display = ref<"chart" | "list">(window.matchMedia("(max-width: 860px)").matches ? "list" : "chart");
const chart = shallowRef<OrgChartDTO | null>(null);
const expanded = shallowRef<Set<string>>(new Set());
const layout = shallowRef<OrgLayout>({ nodes: [], edges: [], bounds: { x: 0, y: 0, width: 0, height: 0 } });
/** Only changes with new data, so expanding a node keeps the visible area. */
const area = shallowRef<Rect>(layout.value.bounds);
const canvas = useTemplateRef("canvas");
const loading = ref(true);
const error = ref("");

const nodes = computed(() => chart.value?.nodes ?? []);
const children = computed(() => childrenByParent(nodes.value));
const rows = computed(() => (display.value === "list" ? visibleRows(nodes.value, expanded.value) : []));

function ownerText(owner: ChartOwnerDTO): string {
  const notes = [
    ...(owner.inactive ? [t("users.statuses.inactive")] : []),
    ...(owner.employee_id ? [] : [t("org.noRecord")]),
  ];
  return notes.length > 0 ? `${owner.name} (${notes.join(", ")})` : owner.name;
}

/** Content of a node, used by chart, list and export. */
function describe(node: ChartNodeDTO): ChartLine[] {
  const title = (text: string): ChartLine => ({ text, tone: "title" });
  const e = node.employee;
  if (e) {
    const home = e.teams.find((team) => team.is_home)?.name;
    const lines: (ChartLine | false)[] = [
      title(e.name),
      Boolean(e.role) && { text: e.role!.name },
      Boolean(node.is_lead) && { text: t("org.isLead") },
      chart.value?.view === "product" && !node.is_home && { text: t("org.furtherMember") },
      chart.value?.view === "line" && e.leads.length > 0 && { text: t("org.leadsTeams", { teams: e.leads.map((x) => x.name).join(", ") }) },
      chart.value?.view === "line" && Boolean(home) && !e.leads.some((x) => x.name === home) && { text: home! },
      Boolean(e.location) && { text: `${e.location!.name}, ${countryName(e.location!.country_code, locale.value)}` },
      e.tags.length > 0 && { text: e.tags.map((x) => x.name).join(" · ") },
    ];
    return lines.filter((line) => line !== false);
  }
  if (node.kind === "group") {
    return [
      title(t(`org.groups.${node.group}`)),
      ...(node.applications ?? []).map(applicationLine),
    ];
  }
  if (node.kind === "team") {
    return [
      title(node.name),
      node.lead
        ? { text: t("org.leadIs", { name: node.lead.name }), employeeId: node.lead.id }
        : { text: t("org.noLead"), tone: "warn" },
    ];
  }
  return [
    title(node.name),
    { text: t(`org.kinds.${node.kind}`) },
    node.owner
      ? { text: t("org.ownerIs", { name: ownerText(node.owner) }), employeeId: node.owner.employee_id }
      : { text: t("org.noOwner"), tone: "warn" },
    ...(node.applications ?? []).map(applicationLine),
    ...(node.missing_team ? [{ text: t("org.noTeam"), tone: "warn" } as ChartLine] : []),
  ];
}

function applicationLine(app: NonNullable<ChartNodeDTO["applications"]>[number]): ChartLine {
  const parts = [app.owner ? ownerText(app.owner) : t("org.noOwner")];
  if (app.team) parts.push(t("org.teamIs", { name: app.team.name }));
  return { text: `▪ ${app.name}: ${parts.join(", ")}`, componentId: app.id };
}

let requestId = 0;
async function load() {
  if (!authStore.accessToken) return;
  const id = ++requestId;
  loading.value = true;
  error.value = "";
  try {
    const result = await orgApi.getChart(authStore.accessToken, view.value, top.value, filter.value);
    if (id !== requestId) return;
    chart.value = result;
    expanded.value = initialExpanded(result.nodes, result.filtered);
    layout.value = layoutOrgChart(result.nodes, expanded.value, describe);
    area.value = layout.value.bounds;
  } catch (err) {
    if (id === requestId) error.value = orgError(err);
  } finally {
    if (id === requestId) loading.value = false;
  }
}

let debounce: ReturnType<typeof setTimeout> | undefined;
watch(filter, () => {
  clearTimeout(debounce);
  debounce = setTimeout(() => void load(), 200);
});
watch([view, top, () => props.revision], () => void load());
watch(locale, () => (layout.value = layoutOrgChart(nodes.value, expanded.value, describe)));
onMounted(load);
onBeforeUnmount(() => clearTimeout(debounce));

function toggle(id: string) {
  const next = new Set(expanded.value);
  if (!next.delete(id)) next.add(id);
  const before = layout.value.nodes.find((node) => node.id === id)?.position;
  expanded.value = next;
  layout.value = keepInPlace(layoutOrgChart(nodes.value, next, describe), id, before);
}

function openNode(node: ChartNodeDTO) {
  if (node.kind === "employee" && node.entity_id) emit("open", node.entity_id);
  else if (node.entity_id) void router.push(`/inventory/${node.entity_id}`);
}

function openLine(line: ChartLine, node: ChartNodeDTO) {
  if (line.employeeId) emit("open", line.employeeId);
  else if (line.componentId) void router.push(`/inventory/${line.componentId}`);
  else openNode(node);
}

const isLink = (line: ChartLine, node: ChartNodeDTO) =>
  Boolean(line.employeeId || line.componentId || (line.tone === "title" && node.entity_id));

const orgData = (data: unknown) => data as OrgNodeData;

function exportSvg() {
  if (!canvas.value) return;
  const boxes = new Map(canvas.value.boxes().map((box) => [box.id, box]));
  const routes = canvas.value.routes();
  const svg = buildArmSvg({
    nodes: layout.value.nodes.flatMap((n) => {
      const box = boxes.get(n.id);
      return box && n.data ? [{ ...box, lines: n.data.lines, shape: n.data.shape, isContainer: false }] : [];
    }),
    edges: layout.value.edges.flatMap((e) => {
      const route = routes.get(e.id);
      return route && e.data ? [{ ...e.data, route, label: "" }] : [];
    }),
    footer: [`PanoptiCore · ${t(`org.view.${view.value}`)} · ${new Date().toLocaleDateString(locale.value)}`],
    resolveColor: resolveCssColor,
  });
  downloadFile(svg, `organization-${view.value}.svg`, "image/svg+xml;charset=utf-8");
}
</script>

<template>
  <div class="pc-page">
    <div class="pc-toolbar">
      <div class="pc-seg" role="group" :aria-label="t('org.viewLabel')">
        <button v-for="v in ['line', 'product'] as const" :key="v" type="button" class="pc-seg__btn" :aria-pressed="view === v" @click="view = v">
          {{ t(`org.view.${v}`) }}
        </button>
      </div>
      <select v-if="view === 'product'" v-model="top" :aria-label="t('org.topLabel')">
        <option value="domain">{{ t("org.top.domain") }}</option>
        <option value="capability">{{ t("org.top.capability") }}</option>
      </select>
      <span class="pc-toolbar__spacer" />
      <span v-if="chart" class="pc-toolbar__label" role="status">
        {{ t(chart.filtered ? "org.matches" : "org.people", { count: chart.people }, chart.people) }}
      </span>
      <div class="pc-seg" role="group" :aria-label="t('org.displayLabel')">
        <button v-for="d in ['chart', 'list'] as const" :key="d" type="button" class="pc-seg__btn" :aria-pressed="display === d" @click="display = d">
          {{ t(`org.display.${d}`) }}
        </button>
      </div>
      <HButton v-if="display === 'chart'" :label="t('arm.exportSvgAction')" variant="secondary" :disabled="nodes.length === 0" @click="exportSvg" />
    </div>
    <div class="pc-toolbar"><PeopleFilterBar v-model="filter" :lists="lists" /></div>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>

    <div v-if="nodes.length === 0 && !loading && !error" class="pc-section">
      <p class="pc-empty pc-empty__text">{{ t(chart?.filtered ? "org.emptyFilter" : "org.emptyChart") }}</p>
    </div>

    <DiagramCanvas v-else-if="display === 'chart'" ref="canvas" :nodes="layout.nodes" :edges="layout.edges" :bounds="area">
      <template #node="{ id, data }">
        <div
          class="org-node"
          :class="{ 'is-dimmed': orgData(data).dto.kind === 'employee' && !orgData(data).dto.matches }"
          :style="{
            borderColor: data.shape.stroke,
            borderWidth: `${data.shape.strokeWidth}px`,
            borderStyle: data.shape.dash ? 'dashed' : 'solid',
            background: data.shape.fill,
          }"
        >
          <template v-for="line in orgData(data).content" :key="line.key">
            <button
              v-if="isLink(line, orgData(data).dto)"
              type="button"
              class="org-node__line org-node__link"
              :class="line.tone && `is-${line.tone}`"
              @click.stop="openLine(line, orgData(data).dto)"
            >
              {{ line.text }}
            </button>
            <span v-else class="org-node__line" :class="line.tone && `is-${line.tone}`">{{ line.text }}</span>
          </template>
          <button
            v-if="orgData(data).hasChildren"
            type="button"
            class="org-node__toggle"
            :aria-expanded="orgData(data).expanded"
            :aria-label="t(orgData(data).expanded ? 'org.collapse' : 'org.expand', { name: orgData(data).content[0].text })"
            @click.stop="toggle(id)"
          >
            <span aria-hidden="true">{{ orgData(data).expanded ? "−" : "+" }}</span>
            {{ t("org.people", { count: orgData(data).dto.people_below }, orgData(data).dto.people_below) }}
          </button>
        </div>
      </template>
    </DiagramCanvas>

    <ul v-else class="org-list">
      <li v-for="row in rows" :key="row.node.id" class="org-list__row" :style="{ '--level': row.level }">
        <button
          v-if="children.has(row.node.id)"
          type="button"
          class="org-list__toggle"
          :aria-expanded="expanded.has(row.node.id)"
          :aria-label="t(expanded.has(row.node.id) ? 'org.collapse' : 'org.expand', { name: describe(row.node)[0].text })"
          @click="toggle(row.node.id)"
        >
          {{ expanded.has(row.node.id) ? "−" : "+" }}
        </button>
        <span v-else class="org-list__toggle" aria-hidden="true" />
        <div class="org-list__content" :class="{ 'is-dimmed': row.node.kind === 'employee' && !row.node.matches }">
          <span class="pc-sr-only">{{ t("org.level", { level: row.level + 1 }) }}</span>
          <template v-for="(line, i) in describe(row.node)" :key="i">
            <button
              v-if="isLink(line, row.node)"
              type="button"
              class="org-node__link org-list__line"
              :class="line.tone && `is-${line.tone}`"
              @click="openLine(line, row.node)"
            >
              {{ line.text }}
            </button>
            <span v-else class="org-list__line" :class="line.tone && `is-${line.tone}`">{{ line.text }}</span>
          </template>
        </div>
        <span v-if="children.has(row.node.id)" class="pc-muted org-list__count">
          {{ t("org.people", { count: row.node.people_below }, row.node.people_below) }}
        </span>
      </li>
    </ul>
  </div>
</template>

<style scoped lang="scss">
.org-node {
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  width: 100%;
  height: 100%;
  padding: 9px 13px;
  border-radius: 12px;
  color: var(--foreground);
  font-family: var(--font);
  font-size: 13px;
  line-height: 18px;

  &.is-dimmed {
    color: var(--muted);
  }

  &__line {
    max-width: 100%;
    white-space: pre;
  }

  &__link {
    padding: 0;
    border: none;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;

    &:hover {
      color: var(--accent-text);
      text-decoration: underline;
    }

    &:focus-visible {
      outline: none;
      border-radius: 4px;
      box-shadow: var(--focus-ring);
    }
  }

  &__toggle {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    height: 20px;
    margin-top: auto;
    padding: 0 0.5rem 0 0.35rem;
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    background: var(--surface);
    color: var(--muted);
    font: inherit;
    font-size: 11px;
    line-height: 1;
    cursor: pointer;

    &:hover {
      color: var(--foreground);
    }

    &:focus-visible {
      outline: none;
      box-shadow: var(--focus-ring);
    }
  }
}

.is-title {
  font-weight: 600;
}

.is-warn {
  color: var(--warn-text);
}

.org-list {
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--border);
  border-radius: var(--pc-radius-lg);
  background: var(--surface);

  &__row {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
    padding: 0.55rem 0.8rem;
    padding-left: calc(0.8rem + var(--level) * 1.4rem);
    font-size: 0.875rem;

    & + & {
      border-top: 1px solid var(--border);
    }
  }

  &__toggle {
    flex-shrink: 0;
    width: 24px;
    height: 24px;
  }

  button.org-list__toggle {
    padding: 0;
    border: 1px solid var(--border-strong);
    border-radius: 6px;
    background: var(--surface);
    color: var(--foreground);
    font: inherit;
    line-height: 1;
    cursor: pointer;

    &:focus-visible {
      outline: none;
      box-shadow: var(--focus-ring);
    }
  }

  &__content {
    display: flex;
    flex: 1;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.1rem 0.9rem;
    min-width: 0;
    padding-top: 0.1rem;

    &.is-dimmed {
      color: var(--muted);
    }
  }

  &__line {
    font-size: 0.82rem;

    &:not(.is-title, .is-warn) {
      color: var(--muted);
    }

    &.is-title {
      font-size: 0.9rem;
    }
  }

  &__count {
    flex-shrink: 0;
    padding-top: 0.15rem;
    font-size: 0.78rem;
  }
}

@media (max-width: 640px) {
  .org-list__row {
    padding-left: calc(0.6rem + var(--level) * 0.7rem);
  }

  .org-list__count {
    display: none;
  }
}
</style>
