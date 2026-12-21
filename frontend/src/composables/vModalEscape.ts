import type { Directive } from "vue";

type Handler = () => void;
const handlers = new WeakMap<HTMLElement, (ev: KeyboardEvent) => void>();

/**
 * `v-modal-escape="close"`: closes an inline modal on Escape (independent of focus)
 * and focuses its first form control when it appears.
 */
export const vModalEscape: Directive<HTMLElement, Handler> = {
  mounted(el, binding) {
    const listener = (ev: KeyboardEvent) => {
      if (ev.key === "Escape") binding.value?.();
    };
    handlers.set(el, listener);
    window.addEventListener("keydown", listener);
    requestAnimationFrame(() => {
      el.querySelector<HTMLElement>(
        "input:not([type=hidden]):not([disabled]), select:not([disabled]), textarea:not([disabled])",
      )?.focus();
    });
  },
  unmounted(el) {
    const listener = handlers.get(el);
    if (listener) window.removeEventListener("keydown", listener);
    handlers.delete(el);
  },
};
