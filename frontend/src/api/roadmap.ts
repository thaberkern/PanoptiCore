import { type LandscapeSelection, type LifecyclePhase, request } from "@/api/client";
import type { PersonDTO } from "@/api/tasks";
import type { TechAssetDTO } from "@/api/technology";

/** Roadmap, initiatives and scenarios (SPEC-0025). */
export type AssetDTO = TechAssetDTO;

export interface SegmentDTO {
  phase: LifecyclePhase;
  from: string;
  to: string;
}

export interface DeviationDTO {
  phase: LifecyclePhase;
  since: string;
}

export type ChangeKind = "introduce" | "change" | "replace" | "retire";

export interface PlannedRelationDTO {
  source_id: string;
  target_id: string;
  relation_type: string;
}

export interface ChangePayloadDTO {
  name?: string;
  type?: string;
  element_type_id?: string;
  attributes?: Record<string, unknown>;
  add_relations?: PlannedRelationDTO[];
  remove_relations?: string[];
}

export interface PlannedChangeDTO {
  id: string;
  initiative_id: string | null;
  scenario_id: string | null;
  kind: ChangeKind;
  component_id: string | null;
  draft_key: string;
  effective_date: string;
  description: string;
  payload: ChangePayloadDTO;
  done_at: string | null;
  version: number;
  asset: AssetDTO;
  successors: AssetDTO[];
  initiative: AssetDTO | null;
  relations: { id: string; action: "add" | "remove"; relation_type: string; source: AssetDTO; target: AssetDTO }[];
  overdue: boolean;
  outdated: boolean;
}

export interface ChangeInput {
  kind?: ChangeKind;
  component_id?: string;
  effective_date?: string;
  description?: string;
  successor_ids?: string[];
  payload?: ChangePayloadDTO;
  confirm?: boolean;
  version?: number;
}

export interface ConflictDTO {
  kind: "dependency" | "capability" | "successor" | "initiative";
  date: string;
  asset: AssetDTO;
  other: AssetDTO;
}

export interface RoadmapItemDTO extends AssetDTO {
  phase: LifecyclePhase;
  segments: SegmentDTO[];
  changes: PlannedChangeDTO[];
  deviation: DeviationDTO | null;
  conflicts: number;
  domains: string[];
  capabilities: string[];
  products: string[];
  initiatives: string[];
}

export interface InitiativeDTO extends AssetDTO {
  status: string;
  start: string;
  end: string;
  owner: string;
  team: string;
  parent_id: string | null;
  open_changes: number;
  overdue_changes: number;
}

export interface RoadmapDTO {
  today: string;
  items: RoadmapItemDTO[];
  total: number;
  initiatives: InitiativeDTO[];
  conflicts: ConflictDTO[];
  groups: AssetDTO[];
}

export interface AssetRoadmapDTO {
  segments: SegmentDTO[];
  deviation: DeviationDTO | null;
  invalid_dates: string[];
  changes: PlannedChangeDTO[];
  predecessors: AssetDTO[];
  successors: AssetDTO[];
  conflicts: ConflictDTO[];
}

export interface RoadmapSummaryDTO {
  deviations: number;
  conflicts: number;
  overdue_changes: number;
}

export interface LandscapeChangesDTO {
  at: string;
  added: AssetDTO[];
  changed: AssetDTO[];
  retired: AssetDTO[];
}

export type ScenarioStatus = "Draft" | "InReview" | "Approved" | "Rejected";

export interface ScenarioDTO {
  id: string;
  name: string;
  description: string;
  target_date: string;
  status: ScenarioStatus;
  initiative_id: string | null;
  version: number;
  updated_at: string;
  owner: PersonDTO | null;
  editors: PersonDTO[];
  changes_count: number;
  outdated_count: number;
  can_edit: boolean;
  changes?: PlannedChangeDTO[];
}

export interface ScenarioInput {
  name?: string;
  description?: string;
  target_date?: string;
  status?: ScenarioStatus;
  editor_ids?: string[];
  copy_of?: string;
  version?: number;
}

export interface ComparisonColumnDTO {
  id: string;
  name: string;
  date: string;
  applications: number;
  introduced: AssetDTO[];
  retired: AssetDTO[];
  kpis: { key: string; name: string; unit: string; direction: string; value: number | null; status: string }[];
  unsupported_capabilities: AssetDTO[];
  conflicts: ConflictDTO[];
  high_risk_applications: number;
}

const send = <T>(token: string, method: string, path: string, body?: unknown, version?: number) =>
  request<T>(`/api/v1${path}`, {
    method,
    token,
    ...(body !== undefined && { body: JSON.stringify(body) }),
    ...(version !== undefined && { headers: { "If-Match": `"${version}"` } }),
  });

export const roadmapApi = {
  get: (token: string) => request<RoadmapDTO>("/api/v1/roadmap", { token }),
  summary: (token: string) => request<RoadmapSummaryDTO>("/api/v1/roadmap/summary", { token }),
  asset: (token: string, id: string) => request<AssetRoadmapDTO>(`/api/v1/components/${id}/roadmap`, { token }),
  differences: (token: string, selection: LandscapeSelection) =>
    request<LandscapeChangesDTO>(`/api/v1/landscape/changes?${new URLSearchParams({ ...selection })}`, { token }),

  initiativeChanges: (token: string, id: string) =>
    request<{ items: PlannedChangeDTO[] }>(`/api/v1/initiatives/${id}/changes`, { token }),
  addChange: (token: string, owner: "initiatives" | "scenarios", id: string, input: ChangeInput) =>
    send<PlannedChangeDTO>(token, "POST", `/${owner}/${id}/changes`, input),
  updateChange: (token: string, change: PlannedChangeDTO, input: ChangeInput) =>
    send<PlannedChangeDTO>(token, "PATCH", `/planned-changes/${change.id}`, input, change.version),
  deleteChange: (token: string, change: PlannedChangeDTO) =>
    send<void>(token, "DELETE", `/planned-changes/${change.id}`, undefined, change.version),
  completeChange: (
    token: string,
    change: PlannedChangeDTO,
    input: { done_on: string; relations: { relation_id: string; successor_id: string }[] },
  ) => send<PlannedChangeDTO>(token, "POST", `/planned-changes/${change.id}/complete`, input, change.version),

  scenarios: (token: string) => request<{ items: ScenarioDTO[]; total: number }>("/api/v1/scenarios?limit=200", { token }),
  scenario: (token: string, id: string) => request<ScenarioDTO>(`/api/v1/scenarios/${id}`, { token }),
  createScenario: (token: string, input: ScenarioInput) => send<ScenarioDTO>(token, "POST", "/scenarios", input),
  updateScenario: (token: string, scenario: ScenarioDTO, input: ScenarioInput) =>
    send<ScenarioDTO>(token, "PATCH", `/scenarios/${scenario.id}`, input, scenario.version),
  deleteScenario: (token: string, id: string) => send<void>(token, "DELETE", `/scenarios/${id}`),
  approveScenario: (token: string, scenario: ScenarioDTO) =>
    send<ScenarioDTO>(token, "POST", `/scenarios/${scenario.id}/approve`, undefined, scenario.version),
  compare: (token: string, ids: string[], date: string) =>
    request<{ columns: ComparisonColumnDTO[] }>(
      `/api/v1/scenarios/compare?${new URLSearchParams({ ids: ids.join(","), ...(date && { date }) })}`,
      { token },
    ),
};
