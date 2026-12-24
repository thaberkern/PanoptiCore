<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { type ComponentTechnologyDTO, type TechCauseView, technologyApi } from "@/api/technology";
import LevelTag from "@/components/technology/LevelTag.vue";
import RiskCause from "@/components/technology/RiskCause.vue";
import { HButton, HInput } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { vModalEscape } from "@/composables/vModalEscape";
import { useAuthStore } from "@/stores/auth";
import { formatDate } from "@/utils/format";

/** Causes of the technology risk of a Fact Sheet and accepted risks. */
const props = defineProps<{ componentId: string; technology: ComponentTechnologyDTO }>();
const emit = defineEmits<{ changed: [] }>();

const { t, locale } = useI18n();
const authStore = useAuthStore();
const { busy, error, run } = useAction();

const today = new Date().toISOString().slice(0, 10);
const latest = computed(() => {
  const day = new Date();
  day.setUTCFullYear(day.getUTCFullYear() + 1);
  return day.toISOString().slice(0, 10);
});
const accepting = ref<TechCauseView | null>(null);
const reason = ref("");
const until = ref("");

function start(cause: TechCauseView) {
  accepting.value = cause;
  reason.value = "";
  until.value = "";
  error.value = "";
}
async function accept() {
  const cause = accepting.value;
  if (!cause) return;
  const input = { product_id: cause.product_id, cycle: cause.cycle, reason: reason.value, valid_until: until.value };
  if (await run((token) => technologyApi.accept(token, props.componentId, input))) {
    accepting.value = null;
    emit("changed");
  }
}
async function withdraw(id: string) {
  if (await run((token) => technologyApi.withdraw(token, props.componentId, id))) emit("changed");
}
</script>

<template>
  <section v-if="technology.causes.length > 0 || technology.acceptances.length > 0" class="pc-section">
    <template v-if="technology.causes.length > 0">
      <h2 class="pc-section__title">{{ t("tech.causes") }}</h2>
      <ul class="causes">
        <li v-for="(cause, index) in technology.causes" :key="index">
          <LevelTag :level="cause.level" :accepted="cause.accepted" />
          <RiskCause :cause="cause" />
          <HButton
            v-if="authStore.canDelete && !cause.accepted"
            :label="t('tech.accept')"
            variant="ghost"
            size="sm"
            @click="start(cause)"
          />
        </li>
      </ul>
    </template>
    <template v-if="technology.acceptances.length > 0">
      <h2 class="pc-section__title">{{ t("tech.acceptances") }}</h2>
      <ul class="causes">
        <li v-for="a in technology.acceptances" :key="a.id">
          <span>
            <strong>{{ a.product_id }} {{ a.cycle }}</strong>
            <span class="pc-muted">
              {{ t("tech.acceptedUntil", { date: formatDate(a.valid_until, locale), user: a.created_by }) }}
              <template v-if="a.valid_until < today">({{ t("tech.acceptExpired") }})</template>
            </span>
            <br />{{ a.reason }}
          </span>
          <HButton v-if="authStore.canDelete" :label="t('tech.withdraw')" variant="ghost" size="sm" :disabled="busy" @click="withdraw(a.id)" />
        </li>
      </ul>
    </template>
    <p v-if="error && !accepting" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>

    <div v-if="accepting" class="pc-modal-backdrop" @click.self="accepting = null">
      <form
        v-modal-escape="() => (accepting = null)"
        class="pc-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="accept-title"
        @submit.prevent="accept"
      >
        <div class="pc-modal__head">
          <h2 id="accept-title" class="pc-modal__title">
            {{ t("tech.acceptTitle", { product: accepting.product, cycle: accepting.cycle }) }}
          </h2>
        </div>
        <p class="pc-hint">{{ t("tech.acceptHint") }}</p>
        <HInput v-model="reason" :label="t('tech.acceptReason')" maxlength="2000" required />
        <HInput v-model="until" type="date" :label="t('tech.acceptUntil')" :min="today" :max="latest" required />
        <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
        <div class="pc-form-actions">
          <HButton :label="t('common.cancel')" variant="secondary" @click="accepting = null" />
          <HButton :label="t('tech.accept')" type="submit" :loading="busy" />
        </div>
      </form>
    </div>
  </section>
</template>

<style scoped lang="scss">
.causes {
  display: grid;
  gap: 0.6rem;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 0.875rem;

  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem 0.75rem;
  }
}
</style>
