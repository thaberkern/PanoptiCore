import type { ADRStatus } from "@/api/client";
import type { StatusColor } from "@/components/ui/types";

export const ADR_STATUSES: ADRStatus[] = ["Draft", "Proposed", "Accepted", "Deprecated", "Rejected"];

/** Harbor status color for an ADR status (shared by directory and asset panel). */
export function adrStatusColor(status: ADRStatus): StatusColor {
  switch (status) {
    case "Accepted":
      return "success";
    case "Proposed":
      return "info";
    case "Deprecated":
      return "warning";
    case "Rejected":
      return "danger";
    default:
      return "neutral";
  }
}
