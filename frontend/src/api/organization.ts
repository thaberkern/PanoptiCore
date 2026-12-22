import { request } from "@/api/client";

/** Employees, teams and organization charts (SPEC-0024). */
export interface RefDTO {
  id: string;
  name: string;
}

export interface EmployeeTagDTO extends RefDTO {
  employees?: number;
}

export interface LocationDTO extends RefDTO {
  city: string;
  country_code: string;
  employees?: number;
}

export interface OrgRoleDTO extends RefDTO {
  sort_order: number;
  employees?: number;
}

export interface EmployeeDTO extends RefDTO {
  email: string;
  external_id?: string;
  location?: LocationDTO;
  role?: OrgRoleDTO;
  tags: RefDTO[];
  teams: (RefDTO & { is_home: boolean })[];
  /** Teams led by this person. */
  leads: RefDTO[];
  /** Supervisor set for this person; `supervisor` is the effective one. */
  manager_id?: string;
  supervisor?: RefDTO & { source: "manual" | "team" };
  version: number;
}

export interface EmployeeDetailDTO extends EmployeeDTO {
  reports: RefDTO[];
  user?: { id: string; display_name: string; inactive?: boolean };
  owned_components: (RefDTO & { type: string })[];
}

export interface EmployeeInput {
  name: string;
  email: string;
  external_id: string | null;
  location_id: string | null;
  role_id: string | null;
  manager_id: string | null;
  tag_ids: string[];
  team_ids: string[];
  home_team_id: string | null;
}

export interface TeamOverviewDTO extends RefDTO {
  lead?: RefDTO;
  home_members: number;
  other_members: number;
  products: RefDTO[];
  domains: RefDTO[];
}

export interface TeamMembersDTO {
  team_id: string;
  name: string;
  revision: string;
  lead?: RefDTO;
  members: EmployeeDTO[];
}

export interface TeamMembersInput {
  lead_id: string | null;
  revision: string;
  members: { employee_id: string; is_home: boolean }[];
}

export type ChartView = "line" | "product";
export type ChartTop = "domain" | "capability";

export interface ChartOwnerDTO {
  user_id: string;
  name: string;
  email: string;
  inactive?: boolean;
  employee_id?: string;
  matches: boolean;
}

export interface ChartNodeDTO {
  id: string;
  parent_id?: string;
  kind: "employee" | "domain" | "capability" | "product" | "team" | "group";
  group?: "without_supervisor" | "without_domain" | "without_capability" | "without_product";
  entity_id?: string;
  name: string;
  employee?: EmployeeDTO;
  is_lead?: boolean;
  is_home?: boolean;
  owner?: ChartOwnerDTO;
  lead?: RefDTO;
  applications?: (RefDTO & { owner?: ChartOwnerDTO; team?: RefDTO })[];
  missing_team?: boolean;
  matches: boolean;
  people_below: number;
}

export interface OrgChartDTO {
  view: ChartView;
  nodes: ChartNodeDTO[];
  people: number;
  filtered: boolean;
}

export interface PeopleFilter {
  q: string;
  tag: string[];
  location: string[];
  country: string[];
}

export interface ImportIssueDTO {
  row: number;
  field?: string;
  code: string;
  value?: string;
  message: string;
}

export interface ImportReportDTO {
  dry_run: boolean;
  created: number;
  updated: number;
  unchanged: number;
  removed: number;
  changes: { row?: number; id?: string; action: "created" | "updated" | "removed"; name: string; email: string }[];
  errors: ImportIssueDTO[];
  headers: string[];
  mapping: Record<string, string>;
}

export type OrgListKind = "tags" | "locations" | "roles";
interface OrgListEntry {
  tags: EmployeeTagDTO;
  locations: LocationDTO;
  roles: OrgRoleDTO;
}

function peopleQuery(filter: PeopleFilter): URLSearchParams {
  const query = new URLSearchParams();
  if (filter.q.trim()) query.set("q", filter.q.trim());
  for (const key of ["tag", "location", "country"] as const) {
    for (const value of filter[key]) query.append(key, value);
  }
  return query;
}

const json = (body: unknown) => JSON.stringify(body);
const employeePath = (id: string) => `/api/v1/employees/${encodeURIComponent(id)}`;

export const orgApi = {
  listEmployees(token: string, filter: PeopleFilter, limit: number, offset: number) {
    const query = peopleQuery(filter);
    query.set("limit", String(limit));
    query.set("offset", String(offset));
    return request<{ items: EmployeeDTO[]; total: number }>(`/api/v1/employees?${query}`, { token });
  },
  getEmployee(token: string, id: string) {
    return request<EmployeeDetailDTO>(employeePath(id), { token });
  },
  createEmployee(token: string, payload: EmployeeInput) {
    return request<EmployeeDTO>("/api/v1/employees", { method: "POST", token, body: json(payload) });
  },
  updateEmployee(token: string, id: string, version: number, payload: EmployeeInput) {
    return request<EmployeeDTO>(employeePath(id), {
      method: "PATCH",
      token,
      headers: { "If-Match": String(version) },
      body: json(payload),
    });
  },
  deleteEmployee(token: string, id: string) {
    return request<void>(employeePath(id), { method: "DELETE", token });
  },
  importEmployees(
    token: string,
    payload: { content: string; mapping?: Record<string, string>; dry_run: boolean; remove_missing: boolean },
  ) {
    return request<ImportReportDTO>("/api/v1/employees/import/csv", { method: "POST", token, body: json(payload) });
  },

  listTeams(token: string) {
    return request<{ items: TeamOverviewDTO[]; total: number }>("/api/v1/organization/teams", { token });
  },
  getTeamMembers(token: string, id: string) {
    return request<TeamMembersDTO>(`/api/v1/teams/${encodeURIComponent(id)}/members`, { token });
  },
  setTeamMembers(token: string, id: string, payload: TeamMembersInput) {
    return request<TeamMembersDTO>(`/api/v1/teams/${encodeURIComponent(id)}/members`, {
      method: "PUT",
      token,
      body: json(payload),
    });
  },

  getChart(token: string, view: ChartView, top: ChartTop, filter: PeopleFilter) {
    const query = peopleQuery(filter);
    query.set("view", view);
    if (view === "product") query.set("top", top);
    return request<OrgChartDTO>(`/api/v1/organization/chart?${query}`, { token });
  },

  list<K extends OrgListKind>(token: string, kind: K) {
    return request<{ items: OrgListEntry[K][]; total: number }>(`/api/v1/organization/${kind}`, { token });
  },
  saveEntry(token: string, kind: OrgListKind, id: string, payload: object) {
    const path = `/api/v1/admin/organization/${kind}`;
    return id
      ? request<RefDTO>(`${path}/${encodeURIComponent(id)}`, { method: "PATCH", token, body: json(payload) })
      : request<RefDTO>(path, { method: "POST", token, body: json(payload) });
  },
  deleteEntry(token: string, kind: OrgListKind, id: string) {
    return request<void>(`/api/v1/admin/organization/${kind}/${encodeURIComponent(id)}`, { method: "DELETE", token });
  },
};
