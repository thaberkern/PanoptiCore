import { reactive } from "vue";

export interface ConfirmOptions {
  title: string;
  message?: string;
  confirmLabel?: string;
  cancelLabel?: string;
  danger?: boolean;
}

interface ConfirmState extends ConfirmOptions {
  open: boolean;
  resolve: ((ok: boolean) => void) | null;
}

/** Single, app-wide confirmation dialog state (rendered by ConfirmDialog.vue in App.vue). */
export const confirmState = reactive<ConfirmState>({
  open: false,
  title: "",
  message: "",
  confirmLabel: "",
  cancelLabel: "",
  danger: false,
  resolve: null,
});

/** Opens the Harbor confirmation dialog and resolves with the user's choice. */
export function confirmDialog(options: ConfirmOptions): Promise<boolean> {
  confirmState.resolve?.(false);
  return new Promise((resolve) => {
    Object.assign(confirmState, {
      message: "",
      confirmLabel: "",
      cancelLabel: "",
      danger: false,
      ...options,
      open: true,
      resolve,
    });
  });
}

export function settleConfirm(ok: boolean) {
  const resolve = confirmState.resolve;
  confirmState.open = false;
  confirmState.resolve = null;
  resolve?.(ok);
}
