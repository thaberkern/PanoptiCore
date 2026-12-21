import { i18n } from "@/i18n";
import { confirmDialog } from "@/composables/useConfirm";

/** Standard "really delete?" question for destructive actions. */
export function confirmDelete(name?: string): Promise<boolean> {
  const t = i18n.global.t;
  return confirmDialog({
    title: name ? t("common.confirmDeleteTitle", { name }) : t("common.confirmDeleteGeneric"),
    message: t("common.confirmDeleteText"),
    confirmLabel: t("common.delete"),
    danger: true,
  });
}
