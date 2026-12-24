import type { TechRiskDTO } from "@/api/technology";

export type LifecyclePhase = "Plan" | "PhaseIn" | "Active" | "PhaseOut" | "EndOfLife";

export interface MetaType {
  key: string;
  label: string;
  layer: string;
  description: string;
}

export interface MetaRelationType {
  key: string;
  label: string;
  source_types: string[];
  target_types: string[];
  description: string;
}

export interface CapabilityLevelDTO {
  level_number: number;
  name: string;
  description: string;
  color_token: string;
}

export type AttributeFieldType =
  | "text"
  | "textarea"
  | "number"
  | "checkbox"
  | "select"
  | "multiselect"
  | "radio"
  | "date"
  | "url";

export interface AttributeOptionDTO {
  value: string;
  label: string;
  color?: string;
}

export interface AttributeAssignmentDTO {
  attribute_id?: string;
  meta_type_key: string;
  is_required: boolean;
  section: string;
  sort_order: number;
}

export interface AttributeDefinitionDTO {
  id: string;
  key: string;
  label: string;
  description: string;
  field_type: AttributeFieldType;
  options: AttributeOptionDTO[];
  default_value?: unknown;
  is_heatmap_eligible: boolean;
  assignments: AttributeAssignmentDTO[];
}

export interface ElementTypeDTO {
  id: string;
  meta_type_key: string;
  capability_level_number?: number | null;
  key: string;
  label: string;
  description: string;
  color_token: string;
}

export interface AttributeSetItemDTO {
  attribute_id: string;
  is_required: boolean;
  sort_order: number;
}

export interface AttributeSetBindingDTO {
  meta_type_key?: string | null;
  element_type_id?: string | null;
  sort_order: number;
}

export interface AttributeSetDTO {
  id: string;
  key: string;
  label: string;
  description: string;
  items: AttributeSetItemDTO[];
  bindings: AttributeSetBindingDTO[];
}

export interface MetaModel {
  types: MetaType[];
  relation_types: MetaRelationType[];
  capability_levels: CapabilityLevelDTO[];
  element_types: ElementTypeDTO[];
  attributes: AttributeDefinitionDTO[];
  attribute_sets: AttributeSetDTO[];
}

export type SubscriptionRole = "Responsible" | "Accountable" | "Observer";

export interface UserSummaryDTO {
  id: string;
  email: string;
  display_name: string;
  /** False for viewers, they cannot confirm a quality seal as owner. */
  can_confirm_seal: boolean;
}

export type UserRoleKey = "Viewer" | "Contributor" | "Architect" | "Admin";
export type UserStatus = "active" | "password_pending" | "inactive";

export interface ManagedUserDTO {
  id: string;
  email: string;
  display_name: string;
  role: UserRoleKey;
  status: UserStatus;
  last_login_at?: string;
  owned_components: number;
}

export interface OneTimePasswordDTO {
  user_id: string;
  one_time_password: string;
  expires_at: string;
}

export interface SubscriptionDTO {
  id: string;
  component_id?: string;
  capability_level_number?: number;
  user_id?: string;
  user_email: string;
  user_display_name: string;
  user_inactive?: boolean;
  role: SubscriptionRole;
  created_at: string;
}

export interface CapabilityAnalyticsNodeDTO {
  id: string;
  name: string;
  type: string;
  description: string;
  level_number: number;
  level_name: string;
  lifecycle_phase: LifecyclePhase;
  subscriptions: SubscriptionDTO[];
  direct_products: ComponentDTO[];
  direct_applications: ComponentDTO[];
  rolled_up_app_count: number;
  rolled_up_applications: ComponentDTO[];
  metric_breakdown: Record<string, number>;
  dominant_value: string;
  cloud_readiness_pct: number;
  children: CapabilityAnalyticsNodeDTO[];
}

export interface CapabilityAnalyticsDTO {
  metric: string;
  root_id?: string;
  levels: CapabilityLevelDTO[];
  available_metrics: AttributeDefinitionDTO[];
  items: CapabilityAnalyticsNodeDTO[];
}

export type QualitySealStatus = "unverified" | "valid" | "broken";

export interface OwnerUserSummaryDTO {
  id: string;
  display_name: string;
  email: string;
  inactive?: boolean;
}

export interface QualitySealTypeIntervalDTO {
  meta_type_key: string;
  capability_level_number?: number | null;
  interval_days: number;
}

export interface QualitySealSettingsDTO {
  default_interval_days: number;
  reminder_lead_days: number;
  type_intervals: QualitySealTypeIntervalDTO[];
  updated_by?: string;
  updated_at: string;
}

export interface ComponentDTO {
  id: string;
  type: string;
  element_type_id?: string;
  parent_id?: string;
  name: string;
  description: string;
  lifecycle_phase: LifecyclePhase;
  lifecycle_dates: Record<string, string>;
  owner_team_id?: string;
  owner_team_name?: string;
  owner_user_id?: string | null;
  owner_user?: OwnerUserSummaryDTO;
  quality_seal_status?: QualitySealStatus;
  quality_seal_interval_days?: number | null;
  quality_seal_effective_interval_days?: number;
  quality_seal_confirmed_at?: string;
  quality_seal_confirmed_by?: string;
  quality_seal_confirmed_by_user?: OwnerUserSummaryDTO;
  quality_seal_expires_at?: string;
  quality_seal_expiring_soon?: boolean;
  tech_risk?: TechRiskDTO;
  tags: string[];
  attributes: Record<string, unknown>;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface ComponentPageDTO {
  items: ComponentDTO[];
  total: number;
  limit: number;
  offset: number;
  next_cursor?: string;
  has_more?: boolean;
}

export interface ComponentVersionDTO {
  entity_id: string;
  version: number;
  snapshot: ComponentDTO;
  changed_by: string;
  changed_at: string;
  change_reason: string;
}

/** Selected landscape: a future day, a scenario or both. Empty means today. */
export interface LandscapeSelection {
  at?: string;
  scenario?: string;
}

export interface RelationDTO {
  id: string;
  source_id: string;
  source_name?: string;
  source_type?: string;
  target_id: string;
  target_name?: string;
  target_type?: string;
  relation_type: string;
  attributes: Record<string, unknown>;
  valid_from?: string | null;
  valid_to?: string | null;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface LoginResponseDTO {
  access_token: string;
  refresh_token: string;
  expires_in: number;
  principal: {
    user_id: string;
    email: string;
    display_name: string;
    roles: UserRoleKey[];
    must_change_password?: boolean;
  };
}

export interface DiagramNodeDTO {
  id: string;
  entity_id: string;
  entity_type: string;
  label: string;
  parent_node_id?: string;
  role: string;
  lifecycle_phase: LifecyclePhase;
  sourcing?: string;
  metadata: Record<string, unknown>;
}

export interface DiagramEdgeDTO {
  id: string;
  relation_id: string;
  source: string;
  target: string;
  relation_type: string;
  label: string;
  is_cross_domain: boolean;
}

export interface AutoDiagramDTO {
  scope: "product" | "domain";
  root_id: string;
  root_name: string;
  generated_at: string;
  nodes: DiagramNodeDTO[];
  edges: DiagramEdgeDTO[];
  source_versions: Record<string, number>;
}

export interface NodePositionDTO {
  x: number;
  y: number;
  width?: number;
  height?: number;
}

export interface PinnedDiagramDTO {
  id: string;
  name: string;
  scope: "product" | "domain";
  root_id: string;
  filters: Record<string, unknown>;
  positions: Record<string, NodePositionDTO>;
  version: number;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface ImpactItemDTO {
  component_id: string;
  name: string;
  type: string;
  lifecycle_phase: LifecyclePhase;
  direction: "upstream" | "downstream";
  hop: number;
  relation_type: string;
}

export interface ImpactAnalysisDTO {
  root_id: string;
  root_name: string;
  max_depth: number;
  upstream: ImpactItemDTO[];
  downstream: ImpactItemDTO[];
}

export interface CapabilityMapNodeDTO {
  id: string;
  name: string;
  type: string;
  description: string;
  lifecycle_phase: LifecyclePhase;
  applications: ComponentDTO[];
  children: CapabilityMapNodeDTO[];
}

export interface FilterRuleDTO {
  field: string;
  operator: string;
  value?: unknown;
}

export interface AdvancedFilterDTO {
  combinator: "AND" | "OR";
  rules: FilterRuleDTO[];
}

export interface SavedFilterDTO {
  id: string;
  name: string;
  scope: "inventory" | "capabilities";
  owner_user_id: string;
  is_shared: boolean;
  filter: AdvancedFilterDTO;
  created_at: string;
  updated_at: string;
}

export type KPICalculationType = "ratio_pct" | "count" | "number_agg";
export type KPIDirection = "higher_is_better" | "lower_is_better";
export type KPIScopeType = "global" | "capability" | "domain" | "team";
export type KPIStatus = "green" | "yellow" | "red" | "no_data";

export interface KPITargetDTO {
  id?: string;
  kpi_id?: string;
  scope_type: KPIScopeType;
  scope_id?: string | null;
  target_value: number;
  warning_threshold: number;
  critical_threshold?: number | null;
  target_date?: string | null;
}

export interface KPIDefinitionDTO {
  id: string;
  key: string;
  name: string;
  description: string;
  category: string;
  calculation_type: KPICalculationType;
  agg_operator?: string;
  agg_field?: string;
  unit: string;
  direction: KPIDirection;
  base_filter: AdvancedFilterDTO;
  matching_filter?: AdvancedFilterDTO | null;
  version: number;
  targets?: KPITargetDTO[];
}

export interface KPIViolationDTO {
  component_id: string;
  name: string;
  type: string;
  lifecycle_phase: LifecyclePhase;
}

export interface KPIEvaluationDTO {
  kpi_id: string;
  key: string;
  name: string;
  description: string;
  category: string;
  calculation_type: KPICalculationType;
  unit: string;
  direction: KPIDirection;
  scope_type: KPIScopeType;
  scope_id?: string | null;
  actual_value: number | null;
  target_value: number;
  warning_threshold: number;
  critical_threshold?: number | null;
  target_date?: string | null;
  status: KPIStatus;
  gap_to_target?: number | null;
  units_to_target: number;
  numerator_count: number;
  denominator_count: number;
  trend_delta?: number | null;
  base_filter: AdvancedFilterDTO;
  matching_filter?: AdvancedFilterDTO | null;
  violating_components?: KPIViolationDTO[];
  evaluated_at: string;
}

export interface KPISnapshotDTO {
  id: string;
  kpi_id: string;
  scope_type: KPIScopeType;
  scope_id?: string | null;
  actual_value: number | null;
  target_value: number;
  status: KPIStatus;
  numerator_count: number;
  denominator_count: number;
  recorded_at: string;
}

export interface KPILandscapeBreadcrumbDTO {
  id: string;
  name: string;
  type: string;
  level_label: string;
}

export interface KPILandscapeTileDTO {
  component_id: string;
  name: string;
  type: string;
  level_label: string;
  lifecycle_phase: LifecyclePhase;
  child_count: number;
  child_type_hint?: string;
  actual_value: number | null;
  target_value: number;
  warning_threshold: number;
  status: KPIStatus;
  numerator_count: number;
  denominator_count: number;
  units_to_target: number;
}

export interface KPILandscapeResponseDTO {
  kpi: KPIDefinitionDTO;
  entry_type: "capability" | "domain";
  parent_id?: string | null;
  breadcrumbs: KPILandscapeBreadcrumbDTO[];
  items: KPILandscapeTileDTO[];
  total: number;
}

export type ADRStatus = "Draft" | "Proposed" | "Accepted" | "Deprecated" | "Rejected";

export interface ADRSectionDefDTO {
  key: string;
  label: string;
  description?: string;
  placeholder?: string;
  is_required: boolean;
  sort_order: number;
}

export interface ADRFieldDefDTO {
  key: string;
  label: string;
  field_type: AttributeFieldType;
  options?: AttributeOptionDTO[];
  is_required: boolean;
  sort_order: number;
}

export interface ADRTypeDTO {
  id: string;
  key: string;
  name: string;
  description: string;
  color_token: string;
  allowed_meta_types: string[];
  extra_sections: ADRSectionDefDTO[];
  custom_fields: ADRFieldDefDTO[];
  created_at?: string;
  updated_at?: string;
}

export interface ADRAssetRefDTO {
  id: string;
  name: string;
  type: string;
}

export interface ArchitectureDecisionDTO {
  id: string;
  adr_number: number;
  code: string;
  adr_type_id: string;
  adr_type_key?: string;
  adr_type_name?: string;
  adr_type_color?: string;
  component_id: string;
  component_name?: string;
  component_type?: string;
  related_component_ids: string[];
  related_assets?: ADRAssetRefDTO[];
  title: string;
  status: ADRStatus;
  decision_date?: string | null;
  deciders: string;
  context: string;
  decision: string;
  extra_sections_data: Record<string, string>;
  custom_fields_data: Record<string, unknown>;
  tags: string[];
  created_by: string;
  updated_by: string;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface InventoryColumnDefDTO {
  key: string;
  visible: boolean;
}

export interface InventoryColumnConfigDTO {
  columns: InventoryColumnDefDTO[];
  default_sort_by: string;
  default_sort_dir: "asc" | "desc";
  is_custom: boolean;
  updated_at?: string;
}

export interface ComponentTreeNodeDTO {
  component: ComponentDTO;
  element_type_label?: string;
  has_children: boolean;
  child_count: number;
}

export interface ComponentTreePageDTO {
  parent_id?: string;
  items: ComponentTreeNodeDTO[];
  total: number;
  limit: number;
  offset: number;
  next_cursor?: string;
  has_more?: boolean;
}

export interface BOMEntryDTO {
  id: string;
  component_id: string;
  name: string;
  version: string;
  vendor: string;
  package_type: string;
  purl: string;
  license: string;
  source: string;
  source_component_id?: string;
  source_component_name?: string;
  created_at: string;
  updated_at: string;
}

export interface BOMImportResultDTO {
  format: string;
  mode: string;
  imported: number;
  items: BOMEntryDTO[];
}

export interface CSVParseResponseDTO {
  session_id: string;
  filename: string;
  delimiter: string;
  headers: string[];
  row_count: number;
  preview: string[][];
}

export interface CSVMappingConfigDTO {
  meta_type_key: string;
  hierarchy_mode: "wide" | "parent_ref" | "flat";
  duplicate_strategy: "upsert" | "skip";
  column_mapping: Record<string, string>;
  value_mapping: Record<string, Record<string, string>>;
  default_values: Record<string, unknown>;
}

export interface CSVImportReportDTO {
  dry_run: boolean;
  total_rows: number;
  created: number;
  updated: number;
  skipped: number;
  failed: number;
  issues: { row: number; message: string }[];
}

export interface CSVImportTemplateDTO {
  id: string;
  name: string;
  meta_type_key: string;
  hierarchy_mode: "wide" | "parent_ref" | "flat";
  duplicate_strategy: "upsert" | "skip";
  column_mapping: Record<string, string>;
  value_mapping: Record<string, Record<string, string>>;
  default_values: Record<string, unknown>;
}

export class ApiError extends Error {
  status: number;
  /** Machine-readable problem code, e.g. `EMAIL_TAKEN`. */
  code: string;
  constructor(status: number, message: string, code = "") {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export interface AuthInterceptor {
  onRefresh?: () => Promise<string | null>;
  onUnauthorized?: () => void;
}

let authInterceptor: AuthInterceptor = {};
let inFlightRefresh: Promise<string | null> | null = null;

export function registerAuthInterceptor(interceptor: AuthInterceptor) {
  authInterceptor = interceptor;
}

async function tryRefreshToken(): Promise<string | null> {
  if (!authInterceptor.onRefresh) return null;
  if (!inFlightRefresh) {
    inFlightRefresh = authInterceptor.onRefresh().finally(() => {
      inFlightRefresh = null;
    });
  }
  return inFlightRefresh;
}

export async function request<T>(
  path: string,
  options: RequestInit & { token?: string | null; _retried?: boolean } = {},
): Promise<T> {
  const headers = new Headers(options.headers);
  if (!headers.has("Content-Type") && options.body) {
    headers.set("Content-Type", "application/json");
  }
  if (options.token) {
    headers.set("Authorization", `Bearer ${options.token}`);
  }

  const res = await fetch(path, { ...options, headers });
  if (!res.ok) {
    const isAuthEndpoint = path.startsWith("/api/v1/auth/login") || path.startsWith("/api/v1/auth/refresh");
    if (res.status === 401 && !isAuthEndpoint) {
      if (!options._retried) {
        const refreshedToken = await tryRefreshToken();
        if (refreshedToken) {
          return request<T>(path, { ...options, token: refreshedToken, _retried: true });
        }
      }
      authInterceptor.onUnauthorized?.();
    }

    let msg = res.statusText;
    let code = "";
    try {
      const body = (await res.json()) as { detail?: string; error?: string; title?: string; code?: string };
      code = body.code ?? "";
      if (body.detail) msg = body.detail;
      else if (body.error) msg = body.error;
      else if (body.title) msg = body.title;
    } catch {
      // ignore non-json error body
    }
    throw new ApiError(res.status, msg, code);
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return (await res.json()) as T;
}

export const apiClient = {
  login(email: string, password: string) {
    return request<LoginResponseDTO>("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    });
  },

  refresh(refreshToken: string) {
    return request<LoginResponseDTO>("/api/v1/auth/refresh", {
      method: "POST",
      body: JSON.stringify({ refresh_token: refreshToken }),
    });
  },

  getMe(token: string) {
    return request<{ provider: string; principal: LoginResponseDTO["principal"] }>("/api/v1/auth/me", { token });
  },

  changePassword(token: string, currentPassword: string, newPassword: string) {
    return request<LoginResponseDTO>("/api/v1/auth/password", {
      method: "PUT",
      token,
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    });
  },

  listManagedUsers(
    token: string,
    params: { q?: string; role?: string; status?: string; limit: number; offset: number },
  ) {
    const query = new URLSearchParams({ limit: String(params.limit), offset: String(params.offset) });
    if (params.q?.trim()) query.set("q", params.q.trim());
    if (params.role) query.set("role", params.role);
    if (params.status) query.set("status", params.status);
    return request<{ items: ManagedUserDTO[]; total: number }>(`/api/v1/admin/users?${query}`, { token });
  },

  createUser(token: string, payload: { email: string; display_name: string; role: UserRoleKey }) {
    return request<OneTimePasswordDTO>("/api/v1/admin/users", { method: "POST", token, body: JSON.stringify(payload) });
  },

  updateUser(token: string, id: string, payload: { display_name: string; role: UserRoleKey }) {
    return request<void>(`/api/v1/admin/users/${encodeURIComponent(id)}`, {
      method: "PATCH",
      token,
      body: JSON.stringify(payload),
    });
  },

  resetUserPassword(token: string, id: string, revokeTokens: boolean) {
    return request<OneTimePasswordDTO>(`/api/v1/admin/users/${encodeURIComponent(id)}/reset-password`, {
      method: "POST",
      token,
      body: JSON.stringify({ revoke_tokens: revokeTokens }),
    });
  },

  deactivateUser(token: string, id: string) {
    return request<void>(`/api/v1/admin/users/${encodeURIComponent(id)}/deactivate`, { method: "POST", token });
  },

  reactivateUser(token: string, id: string) {
    return request<OneTimePasswordDTO>(`/api/v1/admin/users/${encodeURIComponent(id)}/reactivate`, {
      method: "POST",
      token,
    });
  },

  getMetaModel(token: string) {
    return request<MetaModel>("/api/v1/metamodel", { token });
  },

  listComponents(
    token: string,
    params: {
      q?: string;
      type?: string;
      lifecycle_phase?: string;
      sort_by?: string;
      sort_dir?: "asc" | "desc";
      limit?: number;
      offset?: number;
    } = {},
  ) {
    const query = new URLSearchParams();
    if (params.q) query.set("q", params.q);
    if (params.type) query.set("type", params.type);
    if (params.lifecycle_phase) query.set("lifecycle_phase", params.lifecycle_phase);
    if (params.sort_by) query.set("sort_by", params.sort_by);
    if (params.sort_dir) query.set("sort_dir", params.sort_dir);
    if (params.limit) query.set("limit", String(params.limit));
    if (params.offset !== undefined) query.set("offset", String(params.offset));
    const qs = query.toString();
    return request<ComponentPageDTO>(`/api/v1/components${qs ? `?${qs}` : ""}`, { token });
  },

  queryComponents(
    token: string,
    payload: {
      query?: string;
      filter: AdvancedFilterDTO;
      sort_by?: string;
      sort_dir?: "asc" | "desc";
      cursor?: string;
      limit?: number;
      offset?: number;
    },
  ) {
    return request<ComponentPageDTO>("/api/v1/components/query", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  queryComponentTree(
    token: string,
    payload: {
      parent_id?: string;
      query?: string;
      filter: AdvancedFilterDTO;
      sort_by?: string;
      sort_dir?: "asc" | "desc";
      cursor?: string;
      limit?: number;
      offset?: number;
    },
  ) {
    return request<ComponentTreePageDTO>("/api/v1/components/tree", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  getInventoryColumns(token: string) {
    return request<InventoryColumnConfigDTO>("/api/v1/inventory/columns", { token });
  },

  saveUserInventoryColumns(
    token: string,
    payload: Pick<InventoryColumnConfigDTO, "columns" | "default_sort_by" | "default_sort_dir">,
  ) {
    return request<InventoryColumnConfigDTO>("/api/v1/inventory/columns", {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  resetUserInventoryColumns(token: string) {
    return request<InventoryColumnConfigDTO>("/api/v1/inventory/columns", {
      method: "DELETE",
      token,
    });
  },

  getAdminInventoryColumns(token: string) {
    return request<InventoryColumnConfigDTO>("/api/v1/admin/inventory-columns", { token });
  },

  saveAdminInventoryColumns(
    token: string,
    payload: Pick<InventoryColumnConfigDTO, "columns" | "default_sort_by" | "default_sort_dir">,
  ) {
    return request<InventoryColumnConfigDTO>("/api/v1/admin/inventory-columns", {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  listBOMEntries(token: string, componentId: string, includeChildren = true) {
    return request<{ items: BOMEntryDTO[] }>(
      `/api/v1/components/${encodeURIComponent(componentId)}/bom?include_children=${includeChildren}`,
      { token },
    );
  },

  addBOMEntry(
    token: string,
    componentId: string,
    payload: {
      name: string;
      version: string;
      vendor?: string;
      package_type?: string;
      license?: string;
      purl?: string;
    },
  ) {
    return request<BOMEntryDTO>(`/api/v1/components/${encodeURIComponent(componentId)}/bom`, {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteBOMEntry(token: string, componentId: string, entryId: string) {
    return request<void>(
      `/api/v1/components/${encodeURIComponent(componentId)}/bom/${encodeURIComponent(entryId)}`,
      { method: "DELETE", token },
    );
  },

  importBOM(token: string, componentId: string, rawJson: string, mode: "replace" | "merge" = "replace") {
    return request<BOMImportResultDTO>(
      `/api/v1/components/${encodeURIComponent(componentId)}/bom/import?mode=${mode}`,
      {
        method: "PUT",
        token,
        body: rawJson,
      },
    );
  },

  parseCSVImport(token: string, filename: string, rawCsv: string) {
    return request<CSVParseResponseDTO>(
      `/api/v1/admin/imports/csv/parse?filename=${encodeURIComponent(filename)}`,
      {
        method: "POST",
        token,
        headers: { "Content-Type": "text/csv; charset=utf-8" },
        body: rawCsv,
      },
    );
  },

  getCSVDistinctValues(token: string, sessionId: string, columnMapping: Record<string, string>) {
    return request<{ fields: Record<string, { value: string; count: number }[]> }>(
      `/api/v1/admin/imports/csv/${encodeURIComponent(sessionId)}/distinct-values`,
      {
        method: "POST",
        token,
        body: JSON.stringify({ column_mapping: columnMapping }),
      },
    );
  },

  validateCSVImport(token: string, sessionId: string, cfg: CSVMappingConfigDTO) {
    return request<CSVImportReportDTO>(
      `/api/v1/admin/imports/csv/${encodeURIComponent(sessionId)}/validate`,
      {
        method: "POST",
        token,
        body: JSON.stringify(cfg),
      },
    );
  },

  executeCSVImport(token: string, sessionId: string, cfg: CSVMappingConfigDTO) {
    return request<CSVImportReportDTO>(
      `/api/v1/admin/imports/csv/${encodeURIComponent(sessionId)}/execute`,
      {
        method: "POST",
        token,
        body: JSON.stringify(cfg),
      },
    );
  },

  listCSVTemplates(token: string) {
    return request<{ items: CSVImportTemplateDTO[] }>("/api/v1/admin/imports/templates", { token });
  },

  saveCSVTemplate(token: string, payload: Omit<CSVImportTemplateDTO, "id">) {
    return request<CSVImportTemplateDTO>("/api/v1/admin/imports/templates", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteCSVTemplate(token: string, id: string) {
    return request<void>(`/api/v1/admin/imports/templates/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  listSavedFilters(token: string, scope: "inventory" | "capabilities") {
    return request<{ items: SavedFilterDTO[] }>(`/api/v1/filters?scope=${encodeURIComponent(scope)}`, {
      token,
    });
  },

  saveFilter(
    token: string,
    payload: { id?: string; name: string; scope: "inventory" | "capabilities"; is_shared: boolean; filter: AdvancedFilterDTO },
  ) {
    return request<SavedFilterDTO>("/api/v1/filters", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteSavedFilter(token: string, id: string) {
    return request<void>(`/api/v1/filters/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  async getComponent(token: string, id: string) {
    const res = await request<ComponentDTO & { relations?: RelationDTO[] }>(
      `/api/v1/components/${encodeURIComponent(id)}?include=relations`,
      { token },
    );
    const { relations, ...component } = res;
    return {
      component,
      relations: relations ?? [],
    };
  },

  createComponent(
    token: string,
    payload: {
      type: string;
      element_type_id?: string;
      parent_id?: string;
      name: string;
      description: string;
      lifecycle_phase: LifecyclePhase;
      owner_user_id?: string | null;
      tags?: string[];
      attributes?: Record<string, unknown>;
      change_reason?: string;
    },
  ) {
    return request<ComponentDTO>("/api/v1/components", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  updateComponent(
    token: string,
    id: string,
    expectedVersion: number,
    payload: {
      element_type_id?: string;
      name: string;
      description: string;
      lifecycle_phase: LifecyclePhase;
      /** The request replaces all fields, so values that are not edited must be sent as well. */
      parent_id?: string | null;
      lifecycle_dates?: Record<string, string>;
      owner_team_id?: string | null;
      owner_user_id?: string | null;
      tags: string[];
      attributes?: Record<string, unknown>;
      change_reason?: string;
    },
  ) {
    return request<ComponentDTO>(`/api/v1/components/${encodeURIComponent(id)}`, {
      method: "PUT",
      token,
      headers: { "If-Match": String(expectedVersion) },
      body: JSON.stringify({ ...payload, version: expectedVersion }),
    });
  },

  listComponentVersions(token: string, id: string) {
    return request<{ items: ComponentVersionDTO[] }>(
      `/api/v1/components/${encodeURIComponent(id)}/versions`,
      { token },
    );
  },

  createRelation(
    token: string,
    payload: {
      source_id: string;
      target_id: string;
      relation_type: string;
      attributes?: Record<string, unknown>;
      valid_from?: string;
      valid_to?: string;
      change_reason?: string;
    },
  ) {
    return request<RelationDTO>("/api/v1/relations", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteRelation(token: string, id: string) {
    return request<void>(`/api/v1/relations/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  generateArmDiagram(
    token: string,
    params: {
      scope: "product" | "domain";
      root_id: string;
      depth?: number;
      show_data?: boolean;
      show_capabilities?: boolean;
      show_platforms?: boolean;
    },
    landscape: LandscapeSelection = {},
  ) {
    const query = new URLSearchParams({
      ...landscape,
      scope: params.scope,
      root_id: params.root_id,
    });
    if (params.depth) query.set("depth", String(params.depth));
    if (params.show_data !== undefined) query.set("show_data", String(params.show_data));
    if (params.show_capabilities !== undefined) {
      query.set("show_capabilities", String(params.show_capabilities));
    }
    if (params.show_platforms !== undefined) {
      query.set("show_platforms", String(params.show_platforms));
    }
    return request<AutoDiagramDTO>(`/api/v1/arm/diagrams/generate?${query.toString()}`, { token });
  },

  listDiagrams(token: string) {
    return request<{ items: PinnedDiagramDTO[] }>("/api/v1/arm/diagrams", { token });
  },

  saveDiagram(
    token: string,
    payload: {
      id?: string;
      name: string;
      scope: "product" | "domain";
      root_id: string;
      filters: Record<string, unknown>;
      positions: Record<string, NodePositionDTO>;
    },
  ) {
    return request<PinnedDiagramDTO>("/api/v1/arm/diagrams", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  getImpactAnalysis(token: string, id: string, depth = 2, landscape: LandscapeSelection = {}) {
    return request<ImpactAnalysisDTO>(
      `/api/v1/arm/impact/${encodeURIComponent(id)}?${new URLSearchParams({ ...landscape, depth: String(depth) })}`,
      { token },
    );
  },

  getCapabilityMap(token: string) {
    return request<{ items: CapabilityMapNodeDTO[] }>("/api/v1/capabilities/map", { token });
  },

  getCapabilityAnalytics(
    token: string,
    params: { root_id?: string; max_depth?: number; metric?: string; mine?: boolean } = {},
    landscape: LandscapeSelection = {},
  ) {
    const query = new URLSearchParams({ ...landscape });
    if (params.root_id) query.set("root_id", params.root_id);
    if (params.max_depth) query.set("max_depth", String(params.max_depth));
    if (params.metric) query.set("metric", params.metric);
    if (params.mine) query.set("mine", "true");
    const qs = query.toString();
    return request<CapabilityAnalyticsDTO>(`/api/v1/capabilities/analytics${qs ? `?${qs}` : ""}`, {
      token,
    });
  },

  postCapabilityAnalytics(
    token: string,
    payload: {
      root_id?: string;
      max_depth?: number;
      metric?: string;
      mine?: boolean;
      filter?: AdvancedFilterDTO;
    },
    landscape: LandscapeSelection = {},
  ) {
    return request<CapabilityAnalyticsDTO>(`/api/v1/capabilities/analytics?${new URLSearchParams({ ...landscape })}`, {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  listUsers(token: string, query?: string, limit = 50) {
    const params = new URLSearchParams();
    if (query?.trim()) params.set("q", query.trim());
    params.set("limit", String(limit));
    const qs = params.toString();
    return request<{ items: UserSummaryDTO[]; total?: number }>(`/api/v1/users${qs ? `?${qs}` : ""}`, { token });
  },

  confirmQualitySeal(token: string, id: string) {
    return request<ComponentDTO>(`/api/v1/components/${encodeURIComponent(id)}/quality-seal/confirm`, {
      method: "POST",
      token,
    });
  },

  getQualitySealSettings(token: string) {
    return request<QualitySealSettingsDTO>("/api/v1/admin/quality-seal/settings", { token });
  },

  updateQualitySealSettings(
    token: string,
    payload: {
      default_interval_days: number;
      reminder_lead_days: number;
      type_intervals?: QualitySealTypeIntervalDTO[];
    },
  ) {
    return request<QualitySealSettingsDTO>("/api/v1/admin/quality-seal/settings", {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  listQualitySealAssets(
    token: string,
    params: { q?: string; type?: string; status?: string; limit?: number; offset?: number } = {},
  ) {
    const query = new URLSearchParams();
    if (params.q) query.set("q", params.q);
    if (params.type) query.set("type", params.type);
    if (params.status) query.set("status", params.status);
    if (params.limit != null) query.set("limit", String(params.limit));
    if (params.offset != null) query.set("offset", String(params.offset));
    const qs = query.toString();
    return request<ComponentPageDTO>(`/api/v1/admin/quality-seal/assets${qs ? `?${qs}` : ""}`, { token });
  },

  setQualitySealAssetInterval(token: string, id: string, intervalDays: number | null) {
    return request<ComponentDTO>(`/api/v1/admin/quality-seal/assets/${encodeURIComponent(id)}`, {
      method: "PUT",
      token,
      body: JSON.stringify({ interval_days: intervalDays }),
    });
  },

  listSubscriptions(token: string, params: { component_id?: string; mine?: boolean } = {}) {
    const query = new URLSearchParams();
    if (params.component_id) query.set("component_id", params.component_id);
    if (params.mine) query.set("mine", "true");
    const qs = query.toString();
    return request<{ items: SubscriptionDTO[] }>(`/api/v1/subscriptions${qs ? `?${qs}` : ""}`, {
      token,
    });
  },

  createSubscription(
    token: string,
    payload: { component_id?: string; capability_level_number?: number; user_id: string; role: SubscriptionRole },
  ) {
    return request<SubscriptionDTO>("/api/v1/subscriptions", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteSubscription(token: string, id: string) {
    return request<void>(`/api/v1/subscriptions/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  listCapabilityLevels(token: string) {
    return request<{ items: CapabilityLevelDTO[] }>("/api/v1/admin/capability-levels", { token });
  },

  upsertCapabilityLevel(token: string, levelNumber: number, payload: Omit<CapabilityLevelDTO, "level_number">) {
    return request<CapabilityLevelDTO>(`/api/v1/admin/capability-levels/${levelNumber}`, {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteCapabilityLevel(token: string, levelNumber: number) {
    return request<void>(`/api/v1/admin/capability-levels/${levelNumber}`, {
      method: "DELETE",
      token,
    });
  },

  reorderCapabilityLevels(token: string, order: number[]) {
    return request<{ items: CapabilityLevelDTO[] }>("/api/v1/admin/capability-levels/reorder", {
      method: "PUT",
      token,
      body: JSON.stringify({ order }),
    });
  },

  listAttributes(token: string) {
    return request<{ items: AttributeDefinitionDTO[] }>("/api/v1/admin/attributes", { token });
  },

  createAttribute(token: string, payload: Omit<AttributeDefinitionDTO, "id" | "is_heatmap_eligible">) {
    return request<AttributeDefinitionDTO>("/api/v1/admin/attributes", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  updateAttribute(
    token: string,
    id: string,
    payload: Omit<AttributeDefinitionDTO, "id" | "is_heatmap_eligible">,
  ) {
    return request<AttributeDefinitionDTO>(`/api/v1/admin/attributes/${encodeURIComponent(id)}`, {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteAttribute(token: string, id: string) {
    return request<void>(`/api/v1/admin/attributes/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  createElementType(token: string, payload: Omit<ElementTypeDTO, "id">) {
    return request<ElementTypeDTO>("/api/v1/admin/element-types", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  updateElementType(token: string, id: string, payload: Omit<ElementTypeDTO, "id">) {
    return request<ElementTypeDTO>(`/api/v1/admin/element-types/${encodeURIComponent(id)}`, {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteElementType(token: string, id: string) {
    return request<void>(`/api/v1/admin/element-types/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  createAttributeSet(token: string, payload: Omit<AttributeSetDTO, "id">) {
    return request<AttributeSetDTO>("/api/v1/admin/attribute-sets", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  updateAttributeSet(token: string, id: string, payload: Omit<AttributeSetDTO, "id">) {
    return request<AttributeSetDTO>(`/api/v1/admin/attribute-sets/${encodeURIComponent(id)}`, {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteAttributeSet(token: string, id: string) {
    return request<void>(`/api/v1/admin/attribute-sets/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  listKPIs(token: string, includeTargets = true) {
    const q = includeTargets ? "?include=targets&limit=200" : "?limit=200";
    return request<{ items: KPIDefinitionDTO[]; total: number }>(`/api/v1/kpis${q}`, { token });
  },

  createKPI(token: string, payload: Omit<KPIDefinitionDTO, "id" | "version">) {
    return request<KPIDefinitionDTO>("/api/v1/kpis", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  updateKPI(token: string, id: string, payload: Partial<KPIDefinitionDTO>, version?: number) {
    return request<KPIDefinitionDTO>(`/api/v1/kpis/${encodeURIComponent(id)}`, {
      method: "PATCH",
      token,
      headers: version ? { "If-Match": String(version) } : undefined,
      body: JSON.stringify(payload),
    });
  },

  deleteKPI(token: string, id: string) {
    return request<void>(`/api/v1/kpis/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  upsertKPITarget(token: string, kpiId: string, payload: KPITargetDTO) {
    return request<KPITargetDTO>(`/api/v1/kpis/${encodeURIComponent(kpiId)}/targets`, {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteKPITarget(token: string, kpiId: string, targetId: string) {
    return request<void>(`/api/v1/kpis/${encodeURIComponent(kpiId)}/targets/${encodeURIComponent(targetId)}`, {
      method: "DELETE",
      token,
    });
  },

  evaluateKPIs(
    token: string,
    params?: { scope_type?: KPIScopeType; scope_id?: string; category?: string; includeViolations?: boolean },
  ) {
    const sp = new URLSearchParams({ limit: "200" });
    if (params?.scope_type) sp.set("scope_type", params.scope_type);
    if (params?.scope_id) sp.set("scope_id", params.scope_id);
    if (params?.category) sp.set("category", params.category);
    if (params?.includeViolations) sp.set("include", "violating_components");
    return request<{ items: KPIEvaluationDTO[]; total: number }>(`/api/v1/kpis/evaluate?${sp.toString()}`, { token });
  },

  recordKPISnapshots(token: string, scopeType: KPIScopeType = "global", scopeId?: string) {
    return request<{ items: KPISnapshotDTO[]; total: number }>("/api/v1/kpis/snapshots", {
      method: "POST",
      token,
      body: JSON.stringify({ scope_type: scopeType, scope_id: scopeId || null }),
    });
  },

  listKPISnapshots(token: string, kpiId: string, scopeType: KPIScopeType = "global", scopeId?: string) {
    const sp = new URLSearchParams({ scope_type: scopeType, limit: "50" });
    if (scopeId) sp.set("scope_id", scopeId);
    return request<{ items: KPISnapshotDTO[]; total: number }>(
      `/api/v1/kpis/${encodeURIComponent(kpiId)}/snapshots?${sp.toString()}`,
      { token },
    );
  },

  getKPILandscape(
    token: string,
    kpiId: string,
    params?: { entry_type?: "capability" | "domain"; parent_id?: string },
  ) {
    const sp = new URLSearchParams();
    if (params?.entry_type) sp.set("entry_type", params.entry_type);
    if (params?.parent_id) sp.set("parent_id", params.parent_id);
    const qs = sp.toString();
    return request<KPILandscapeResponseDTO>(
      `/api/v1/kpis/${encodeURIComponent(kpiId)}/landscape${qs ? `?${qs}` : ""}`,
      { token },
    );
  },

  listADRTypes(token: string) {
    return request<{ items: ADRTypeDTO[]; total: number }>("/api/v1/admin/adr-types?limit=200", { token });
  },

  createADRType(token: string, payload: Omit<ADRTypeDTO, "id">) {
    return request<ADRTypeDTO>("/api/v1/admin/adr-types", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  updateADRType(token: string, id: string, payload: Omit<ADRTypeDTO, "id">) {
    return request<ADRTypeDTO>(`/api/v1/admin/adr-types/${encodeURIComponent(id)}`, {
      method: "PUT",
      token,
      body: JSON.stringify(payload),
    });
  },

  deleteADRType(token: string, id: string) {
    return request<void>(`/api/v1/admin/adr-types/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },

  listADRs(
    token: string,
    params?: {
      q?: string;
      component_id?: string;
      include_descendants?: boolean;
      adr_type_id?: string;
      adr_type_key?: string;
      status?: ADRStatus | "";
      limit?: number;
      offset?: number;
    },
  ) {
    const sp = new URLSearchParams({ limit: String(params?.limit ?? 100), offset: String(params?.offset ?? 0) });
    if (params?.q) sp.set("q", params.q);
    if (params?.component_id) sp.set("component_id", params.component_id);
    if (params?.include_descendants) sp.set("include_descendants", "true");
    if (params?.adr_type_id) sp.set("adr_type_id", params.adr_type_id);
    if (params?.adr_type_key) sp.set("adr_type_key", params.adr_type_key);
    if (params?.status) sp.set("status", params.status);
    return request<{ items: ArchitectureDecisionDTO[]; total: number }>(`/api/v1/adrs?${sp.toString()}`, { token });
  },

  getADR(token: string, idOrCode: string) {
    return request<ArchitectureDecisionDTO>(`/api/v1/adrs/${encodeURIComponent(idOrCode)}`, { token });
  },

  createADR(token: string, payload: Partial<ArchitectureDecisionDTO>) {
    return request<ArchitectureDecisionDTO>("/api/v1/adrs", {
      method: "POST",
      token,
      body: JSON.stringify(payload),
    });
  },

  updateADR(token: string, id: string, payload: Partial<ArchitectureDecisionDTO>, version?: number) {
    return request<ArchitectureDecisionDTO>(`/api/v1/adrs/${encodeURIComponent(id)}`, {
      method: "PATCH",
      token,
      headers: version ? { "If-Match": String(version) } : undefined,
      body: JSON.stringify(payload),
    });
  },

  deleteADR(token: string, id: string) {
    return request<void>(`/api/v1/adrs/${encodeURIComponent(id)}`, {
      method: "DELETE",
      token,
    });
  },
};
