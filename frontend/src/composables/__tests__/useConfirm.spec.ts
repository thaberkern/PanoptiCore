import { describe, expect, it } from "vitest";
import { confirmDialog, confirmState, settleConfirm } from "@/composables/useConfirm";

describe("confirmDialog", () => {
  it("opens the dialog and resolves with the user's choice", async () => {
    const pending = confirmDialog({ title: "Delete?", danger: true });
    expect(confirmState.open).toBe(true);
    expect(confirmState.title).toBe("Delete?");
    expect(confirmState.danger).toBe(true);
    settleConfirm(true);
    await expect(pending).resolves.toBe(true);
    expect(confirmState.open).toBe(false);
  });

  it("cancels a still-open dialog when a new one is requested", async () => {
    const first = confirmDialog({ title: "First" });
    const second = confirmDialog({ title: "Second" });
    await expect(first).resolves.toBe(false);
    expect(confirmState.title).toBe("Second");
    settleConfirm(false);
    await expect(second).resolves.toBe(false);
  });
});
