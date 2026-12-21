import { nextTick, onBeforeUnmount, onMounted, type Ref } from "vue";

/**
 * Shared Harbor modal behaviour: Escape closes the dialog (regardless of focus)
 * and the first form control receives focus when the dialog opens.
 */
export function useModal(root: Ref<HTMLElement | null>, onClose: () => void) {
  function onKeydown(ev: KeyboardEvent) {
    if (ev.key === "Escape") {
      ev.stopPropagation();
      onClose();
    }
  }

  onMounted(async () => {
    window.addEventListener("keydown", onKeydown);
    await nextTick();
    const first = root.value?.querySelector<HTMLElement>(
      "input:not([type=hidden]):not([disabled]), select:not([disabled]), textarea:not([disabled])",
    );
    first?.focus();
  });

  onBeforeUnmount(() => window.removeEventListener("keydown", onKeydown));
}
