import type { SupportDate, TechLevel } from "@/api/technology";
import type { StatusColor } from "@/components/ui/types";
import { i18n } from "@/i18n";
import { formatDate } from "@/utils/format";

export const TECH_LEVELS: TechLevel[] = ["high", "medium", "low", "unknown"];

export function levelColor(level: TechLevel): StatusColor {
  return ({ high: "danger", medium: "warning", low: "success", unknown: "neutral" } as const)[level];
}

export function supportText(value: SupportDate | undefined): string {
  if (value === "ended" || value === "supported") return i18n.global.t(`tech.support.${value}`);
  return value ? formatDate(value, i18n.global.locale.value) : i18n.global.t("tech.support.unknown");
}

/** Level as text; accepted risks stay visible and are marked. */
export function riskText(risk: { level: TechLevel; accepted: boolean }): string {
  const { t } = i18n.global;
  return risk.accepted ? t("tech.levelAccepted", { level: t(`tech.level.${risk.level}`) }) : t(`tech.level.${risk.level}`);
}
