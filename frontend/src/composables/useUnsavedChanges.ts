import { onBeforeUnmount, onMounted, type Ref } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate } from "vue-router";
import { confirmDialog } from "@/composables/useConfirm";
import { i18n } from "@/i18n";

function confirmDiscard(): Promise<boolean> {
  const t = i18n.global.t;
  return confirmDialog({
    title: t("common.unsavedTitle"),
    message: t("common.unsavedText"),
    confirmLabel: t("common.discard"),
    cancelLabel: t("common.keepEditing"),
    danger: true,
  });
}

/** Asks before unsaved input is lost by navigating to another page or record, or by closing the tab. */
export function useUnsavedChanges(isDirty: Readonly<Ref<boolean>>) {
  onBeforeRouteLeave((to) => {
    // An expired session has to reach the login page.
    if (!isDirty.value || to.name === "login") return true;
    return confirmDiscard();
  });

  onBeforeRouteUpdate((to, from) => {
    if (!isDirty.value || to.path === from.path) return true;
    return confirmDiscard();
  });

  function onBeforeUnload(event: BeforeUnloadEvent) {
    if (isDirty.value) event.preventDefault();
  }
  onMounted(() => window.addEventListener("beforeunload", onBeforeUnload));
  onBeforeUnmount(() => window.removeEventListener("beforeunload", onBeforeUnload));
}
