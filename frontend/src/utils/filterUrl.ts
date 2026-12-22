import type { AdvancedFilterDTO } from "@/api/client";

/** Encodes an advanced filter for the `?filter=` parameter of inventory and capability map. */
export function encodeFilter(filter: AdvancedFilterDTO): string {
  return btoa(unescape(encodeURIComponent(JSON.stringify(filter))));
}
