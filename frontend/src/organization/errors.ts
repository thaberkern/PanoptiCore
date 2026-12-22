import { ApiError } from "@/api/client";
import { i18n } from "@/i18n";

const KNOWN = ["EMAIL_TAKEN", "NAME_TAKEN", "IN_USE", "VERSION_CONFLICT", "FORBIDDEN"];

/** Message for a failed change to the organization. */
export function orgError(err: unknown): string {
  const t = i18n.global.t;
  if (err instanceof ApiError) {
    if (err.code === "REPORTING_CYCLE") {
      return t("org.errors.REPORTING_CYCLE", { names: err.message.split(": ").slice(1).join(": ") });
    }
    if (KNOWN.includes(err.code)) return t(`org.errors.${err.code}`);
    if (err.status === 400) return t("org.errors.invalid");
  }
  return t("org.errors.failed");
}
