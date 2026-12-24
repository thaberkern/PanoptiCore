import { request } from "@/api/client";

/** Technology risk and end of support (SPEC-0026). */
export type TechLevel = "high" | "medium" | "low" | "unknown";

/** A day, "ended", "supported" or empty for unknown. */
export type SupportDate = string;

export interface TechCauseDTO {
  kind: "support" | "vulnerability";
  component_id: string;
  component_name: string;
  path: string[];
  package: string;
  version: string;
  product_id: string;
  product: string;
  cycle: string;
  support_end?: SupportDate;
  vulnerability?: string;
}

export interface TechRiskDTO {
  component_id: string;
  level: TechLevel;
  accepted: boolean;
  unknown_count: number;
  support_end: SupportDate;
  products: string[];
  cause: TechCauseDTO | null;
  calculated_at: string;
}

export interface TechProductDTO {
  id: string;
  name: string;
  vendor: string;
  category: string;
  link: string;
  aliases: string[];
  purls: string[];
  source: "catalog" | "custom";
}

export interface TechCycleDTO {
  product_id: string;
  cycle: string;
  source: "catalog" | "custom";
  released_on: string;
  active_support: SupportDate;
  security_support: SupportDate;
  extended_support: SupportDate;
  latest_version: string;
  note: string;
}

export interface TechProductDetailDTO extends TechProductDTO {
  cycles: TechCycleDTO[];
}

export interface TechAssetDTO {
  id: string;
  name: string;
  type: string;
}

export interface CycleUseDTO {
  cycle: string;
  dates: TechCycleDTO | null;
  level: TechLevel;
  versions: string[];
  assets?: (TechAssetDTO & { version: string; path: string[] })[];
  asset_count: number;
}

export interface ProductUseDTO {
  product: TechProductDTO;
  level: TechLevel;
  cycles: CycleUseDTO[];
  asset_count: number;
}

export interface TechLevelsDTO {
  high: number;
  medium: number;
  low: number;
  unknown: number;
  none: number;
  accepted: number;
  total: number;
}

export interface TechOverviewDTO {
  levels: TechLevelsDTO;
  quarters: { quarter: string; applications: number }[];
  domains: (TechAssetDTO & { levels: TechLevelsDTO })[];
  capabilities: (TechAssetDTO & { levels: TechLevelsDTO })[];
}

export interface UnassignedDTO {
  name: string;
  vendor: string;
  package_type: string;
  versions: string[];
  asset_count: number;
  suggestions: TechProductDTO[];
}

export interface AssignmentInput {
  name: string;
  vendor: string;
  package_type: string;
  product_id?: string;
  ignored?: boolean;
  reset?: boolean;
}

export interface VulnerabilityDTO {
  id: string;
  aliases: string[];
  severity: "critical" | "high" | "medium" | "low" | "unknown";
  summary: string;
  fixed_in: string;
  first_seen: string;
}

export interface TechEntryDTO {
  entry_id: string;
  relevant: boolean;
  ignored: boolean;
  level: TechLevel;
  product: TechProductDTO | null;
  cycle: TechCycleDTO | null;
  vulnerabilities: { checked_at: string; findings: VulnerabilityDTO[] } | null;
}

export interface TechAcceptanceDTO {
  id: string;
  product_id: string;
  cycle: string;
  reason: string;
  valid_until: string;
  created_by: string;
}

export type TechCauseView = TechCauseDTO & { level: TechLevel; accepted: boolean };

export interface ComponentTechnologyDTO {
  risk: TechRiskDTO | null;
  causes: TechCauseView[];
  entries: TechEntryDTO[];
  acceptances: TechAcceptanceDTO[];
  levels?: TechLevelsDTO;
}

export interface TechSourceDTO {
  key: "endoflife" | "osv";
  enabled: boolean;
  last_success_at: string | null;
  last_error: string;
  needs_confirmation: boolean;
  entries: number;
  outdated: boolean;
}

export interface TechSettingsDTO {
  sources: TechSourceDTO[];
  medium_months: number;
}

export interface CustomProductInput {
  name?: string;
  vendor?: string;
  aliases?: string[];
  cycles?: Pick<TechCycleDTO, "cycle" | "security_support" | "extended_support" | "note">[];
}

interface Page<T> {
  items: T[];
  total: number;
}

function withQuery(path: string, params: Record<string, string | number | undefined>): string {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) if (value) query.set(key, String(value));
  return `${path}?${query}`;
}

const json = (body: unknown) => JSON.stringify(body);
const base = "/api/v1/technologies";
const sources = "/api/v1/admin/technology-sources";
const component = (id: string) => `/api/v1/components/${encodeURIComponent(id)}`;

export const technologyApi = {
  overview: (token: string) => request<TechOverviewDTO>(`${base}/overview`, { token }),
  list: (token: string, params: { q?: string; level?: string; limit?: number; offset?: number }) =>
    request<Page<ProductUseDTO>>(withQuery(base, params), { token }),
  usage: (token: string, id: string) => request<ProductUseDTO>(`${base}/${encodeURIComponent(id)}/usage`, { token }),
  catalog: (token: string, params: { q?: string; source?: string; limit?: number }) =>
    request<Page<TechProductDetailDTO>>(withQuery(`${base}/catalog`, params), { token }),
  unassigned: (token: string, params: { limit?: number; offset?: number }) =>
    request<Page<UnassignedDTO>>(withQuery(`${base}/unassigned`, params), { token }),
  assign: (token: string, items: AssignmentInput[]) =>
    request<void>(`${base}/assignments`, { method: "PUT", token, body: json({ items }) }),
  saveCustom: (token: string, id: string, input: CustomProductInput) =>
    request<TechProductDetailDTO>(id ? `${base}/custom/${encodeURIComponent(id)}` : `${base}/custom`, {
      method: id ? "PATCH" : "POST",
      token,
      body: json(input),
    }),
  deleteCustom: (token: string, id: string) =>
    request<void>(`${base}/custom/${encodeURIComponent(id)}`, { method: "DELETE", token }),
  risks: (token: string, params: { level?: string; until?: string; type?: string; limit?: number; offset?: number }) =>
    request<Page<TechAssetDTO & { risk: TechRiskDTO }>>(withQuery("/api/v1/technology-risks", params), { token }),
  component: (token: string, id: string) => request<ComponentTechnologyDTO>(`${component(id)}/technology`, { token }),
  accept: (token: string, id: string, input: { product_id: string; cycle: string; reason: string; valid_until: string }) =>
    request<TechAcceptanceDTO>(`${component(id)}/risk-acceptances`, { method: "POST", token, body: json(input) }),
  withdraw: (token: string, id: string, acceptanceId: string) =>
    request<void>(`${component(id)}/risk-acceptances/${acceptanceId}`, { method: "DELETE", token }),
  sources: (token: string) => request<TechSettingsDTO>(sources, { token }),
  saveSources: (token: string, input: { enabled?: Record<string, boolean>; medium_months?: number }) =>
    request<TechSettingsDTO>(sources, { method: "PUT", token, body: json(input) }),
  refresh: (token: string, key: string, confirmed: boolean) =>
    request<TechSettingsDTO>(`${sources}/refresh`, { method: "POST", token, body: json({ key, confirmed }) }),
  upload: (token: string, content: string, confirmed: boolean) =>
    request<TechSettingsDTO>(`${sources}/upload${confirmed ? "?confirmed=true" : ""}`, { method: "POST", token, body: content }),
};
