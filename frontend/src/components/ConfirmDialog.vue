<script setup lang="ts">
import { OnyxButton } from "sit-onyx";
import { nextTick, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { confirmState, settleConfirm } from "@/composables/useConfirm";
import { vModalEscape } from "@/composables/vModalEscape";

const { t } = useI18n();
const cancelRef = ref<HTMLElement | null>(null);

watch(
  () => confirmState.open,
  async (open) => {
    if (!open) return;
    await nextTick();
    cancelRef.value?.querySelector("button")?.focus();
  },
);
</script>

<template>
  <div
    v-if="confirmState.open"
    class="pc-modal-backdrop"
    @click.self="settleConfirm(false)"
  >
    <div v-modal-escape="() => settleConfirm(false)" class="pc-modal confirm-dialog" role="alertdialog" aria-modal="true" :aria-label="confirmState.title">
      <div class="confirm-dialog__head">
        <span class="confirm-dialog__icon" :class="{ 'is-danger': confirmState.danger }" aria-hidden="true">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M12 9v4M12 17h.01" />
            <path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z" />
          </svg>
        </span>
        <div>
          <h2 class="pc-modal__title">{{ confirmState.title }}</h2>
          <p v-if="confirmState.message" class="confirm-dialog__msg">{{ confirmState.message }}</p>
        </div>
      </div>
      <div class="pc-form-actions">
        <span ref="cancelRef">
          <OnyxButton :label="confirmState.cancelLabel || t('common.cancel')" mode="outline" @click="settleConfirm(false)" />
        </span>
        <OnyxButton
          :label="confirmState.confirmLabel || t('common.confirm')"
          :color="confirmState.danger ? 'danger' : 'primary'"
          @click="settleConfirm(true)"
        />
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.confirm-dialog {
  max-width: 440px;

  &__head {
    display: flex;
    gap: 0.9rem;
    align-items: flex-start;
  }

  &__icon {
    flex-shrink: 0;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: var(--warn-soft);
    color: var(--warn);

    &.is-danger {
      background: var(--neg-soft);
      color: var(--neg);
    }
  }

  &__msg {
    margin: 0.35rem 0 0;
    font-size: 0.875rem;
    line-height: 1.5;
    color: var(--muted);
  }
}
</style>
