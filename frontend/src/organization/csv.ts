import type { EmployeeDTO, RefDTO } from "@/api/organization";
import { sanitizeCSVCell } from "@/utils/csvSanitize";

export const CSV_COLUMNS = [
  "email",
  "name",
  "external_id",
  "location",
  "role",
  "tags",
  "home_team",
  "teams",
  "manager_email",
] as const;

/** Employees in the format of the import. `all` is needed to resolve supervisors outside the selection. */
export function employeesToCsv(employees: EmployeeDTO[], all: EmployeeDTO[], teams: RefDTO[]): string {
  const emailById = new Map(all.map((e) => [e.id, e.email]));
  const nameCount = new Map<string, number>();
  for (const team of teams) {
    const key = team.name.trim().toLowerCase();
    nameCount.set(key, (nameCount.get(key) ?? 0) + 1);
  }
  // A name that is not unique or contains the separator could not be imported again.
  const teamKey = (team: RefDTO) =>
    team.name.includes("|") || (nameCount.get(team.name.trim().toLowerCase()) ?? 0) > 1 ? team.id : team.name;

  const rows = employees.map((e) => [
    e.email,
    e.name,
    e.external_id ?? "",
    e.location?.name ?? "",
    e.role?.name ?? "",
    e.tags.map((tag) => tag.name).join("|"),
    e.teams.filter((team) => team.is_home).map(teamKey).join(""),
    e.teams.map(teamKey).join("|"),
    (e.manager_id && emailById.get(e.manager_id)) || "",
  ]);
  return [CSV_COLUMNS.join(";"), ...rows.map((row) => row.map(sanitizeCSVCell).join(";"))].join("\r\n") + "\r\n";
}

/** Spreadsheets on Windows often save CSV files in the local encoding instead of UTF-8. */
export function decodeCsv(bytes: ArrayBuffer): string {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder("windows-1252").decode(bytes);
  }
}
