import { ref } from "vue";
import { ApiError } from "@/api/client";
import { i18n } from "@/i18n";
import { useAuthStore } from "@/stores/auth";

/** Localized message for a failed request. Validation details of the API are shown as they are. */
export function errorText(err: unknown): string {
  const { t, te } = i18n.global;
  if (err instanceof ApiError) {
    if (te(`problems.${err.code}`)) return t(`problems.${err.code}`, { detail: err.message });
    if (err.status === 400) return t("problems.invalid", { detail: err.message.replace(/^validation failed: /, "") });
  }
  return t("problems.failed");
}

/** State of the requests of a page or dialog: one at a time, with error and success message. */
export function useAction() {
  const authStore = useAuthStore();
  const busy = ref(false);
  const error = ref("");
  const status = ref("");

  async function run(action: (token: string) => Promise<unknown>, success = ""): Promise<boolean> {
    if (!authStore.accessToken || busy.value) return false;
    busy.value = true;
    error.value = "";
    status.value = "";
    try {
      await action(authStore.accessToken);
      status.value = success;
      return true;
    } catch (err) {
      error.value = errorText(err);
      return false;
    } finally {
      busy.value = false;
    }
  }
  return { busy, error, status, run };
}
