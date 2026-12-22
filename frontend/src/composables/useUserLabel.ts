import { useI18n } from "vue-i18n";

/** Marks users who can no longer sign in, for example as former asset owners. */
export function useUserLabel() {
  const { t } = useI18n();
  return (name: string, inactive?: boolean) => (inactive ? t("users.inactiveName", { name }) : name);
}
