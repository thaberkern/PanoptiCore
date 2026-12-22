import { reactive } from "vue";
import { type EmployeeTagDTO, type LocationDTO, orgApi, type OrgRoleDTO, type TeamOverviewDTO } from "@/api/organization";
import { useAuthStore } from "@/stores/auth";

export interface OrgLists {
  tags: EmployeeTagDTO[];
  locations: LocationDTO[];
  roles: OrgRoleDTO[];
  teams: TeamOverviewDTO[];
}

/** Entries for selections. `load` reads them again, for example after an import. */
export function useOrgLists() {
  const authStore = useAuthStore();
  const lists = reactive<OrgLists>({ tags: [], locations: [], roles: [], teams: [] });

  async function load() {
    const token = authStore.accessToken;
    if (!token) return;
    const [tags, locations, roles, teams] = await Promise.all([
      orgApi.list(token, "tags"),
      orgApi.list(token, "locations"),
      orgApi.list(token, "roles"),
      orgApi.listTeams(token),
    ]);
    Object.assign(lists, { tags: tags.items, locations: locations.items, roles: roles.items, teams: teams.items });
  }

  return { lists, load };
}
