import type { LifecyclePhase } from "@/api/client";

export const LIFECYCLE_PHASES: LifecyclePhase[] = ["Plan", "PhaseIn", "Active", "PhaseOut", "EndOfLife"];

export type StatusColor = "success" | "info" | "warning" | "danger" | "neutral";

/** Harbor status color for a lifecycle phase (shared by inventory, detail and maps). */
export function lifecycleColor(phase: LifecyclePhase | string | undefined): StatusColor {
  if (phase === "Active") return "success";
  if (phase === "Plan" || phase === "PhaseIn") return "info";
  if (phase === "PhaseOut") return "warning";
  if (phase === "EndOfLife") return "danger";
  return "neutral";
}
