<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";
import { ApiError } from "@/api/client";
import { technologyApi, type TechSettingsDTO, type TechSourceDTO } from "@/api/technology";
import { HButton, HInput, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { confirmDialog } from "@/composables/useConfirm";

const { t, locale } = useI18n();
const { busy, error, status, run } = useAction();
const settings = ref<TechSettingsDTO | null>(null);
const months = ref("12");
const fileInput = useTemplateRef<HTMLInputElement[]>("fileInput");

function apply(next: TechSettingsDTO) {
  settings.value = next;
  months.value = String(next.medium_months);
}
onMounted(() => run(async (token) => apply(await technologyApi.sources(token))));

async function toggle(source: TechSourceDTO) {
  if (source.key === "osv" && !source.enabled) {
    const ok = await confirmDialog({
      title: t("tech.sources.osvConfirm"),
      message: t("tech.sources.osvText"),
      confirmLabel: t("tech.sources.enable"),
    });
    if (!ok) return;
  }
  await run(async (token) => apply(await technologyApi.saveSources(token, { enabled: { [source.key]: !source.enabled } })), t("tech.sources.settingsSaved"));
}

/** Asks before a catalog without many used technologies replaces the current one. */
async function replaceCatalog(token: string, send: (token: string, confirmed: boolean) => Promise<TechSettingsDTO>) {
  try {
    apply(await send(token, false));
  } catch (err) {
    const shrinks = err instanceof ApiError && err.code === "CATALOG_SHRINKS";
    const ok =
      shrinks &&
      (await confirmDialog({
        title: t("tech.sources.shrinks"),
        message: t("tech.sources.shrinksText"),
        confirmLabel: t("tech.sources.importAnyway"),
        danger: true,
      }));
    if (!ok) {
      apply(await technologyApi.sources(token));
      throw err;
    }
    apply(await send(token, true));
  }
}

function refresh(source: TechSourceDTO) {
  return run(
    (token) => replaceCatalog(token, (tk, confirmed) => technologyApi.refresh(tk, source.key, confirmed)),
    t(source.key === "osv" ? "tech.sources.requested" : "tech.sources.updated"),
  );
}

async function upload(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const content = await file.text();
  input.value = "";
  await run((token) => replaceCatalog(token, (tk, confirmed) => technologyApi.upload(tk, content, confirmed)), t("tech.sources.updated"));
}

function saveMonths() {
  return run(async (token) => apply(await technologyApi.saveSources(token, { medium_months: Number(months.value) })), t("tech.sources.settingsSaved"));
}
</script>

<template>
  <div class="pc-page">
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <template v-if="settings">
      <section v-for="source in settings.sources" :key="source.key" class="pc-section">
        <div class="pc-section__head">
          <h3 class="pc-section__title">{{ t(`tech.sources.${source.key}`) }}</h3>
          <HTag :label="t(source.enabled ? 'tech.sources.enabled' : 'tech.sources.disabled')" :color="source.enabled ? 'success' : 'neutral'" />
        </div>
        <p class="pc-hint">{{ t(`tech.sources.${source.key}Text`) }}</p>
        <p>
          <template v-if="source.last_success_at">
            {{ t("tech.sources.last", { date: new Date(source.last_success_at).toLocaleString(locale) }) }},
            {{ t(source.key === "osv" ? "tech.sources.packages" : "tech.sources.entries", { count: source.entries }, source.entries) }}
          </template>
          <template v-else>{{ t("tech.sources.never") }}</template>
        </p>
        <p v-if="source.outdated" class="pc-alert pc-alert--warn">{{ t("tech.sources.outdated") }}</p>
        <p v-if="source.last_error" class="pc-alert pc-alert--warn">{{ t("tech.sources.lastError", { message: source.last_error }) }}</p>
        <div class="sources__actions">
          <HButton
            :label="t(source.enabled ? 'tech.sources.disable' : 'tech.sources.enable')"
            :variant="source.enabled ? 'secondary' : 'primary'"
            :disabled="busy"
            @click="toggle(source)"
          />
          <HButton v-if="source.enabled" :label="t('tech.sources.refresh')" variant="secondary" :disabled="busy" @click="refresh(source)" />
          <template v-if="source.key === 'endoflife'">
            <HButton :label="t('tech.sources.upload')" variant="secondary" :disabled="busy" @click="fileInput?.[0]?.click()" />
            <input ref="fileInput" type="file" accept=".json,application/json" hidden @change="upload" />
          </template>
        </div>
        <p v-if="source.key === 'endoflife'" class="pc-hint">{{ t("tech.sources.uploadHint") }}</p>
      </section>
      <form class="pc-section sources__limits" @submit.prevent="saveMonths">
        <HInput v-model="months" type="number" min="1" max="60" :label="t('tech.sources.medium')" required />
        <div><HButton :label="t('common.save')" type="submit" :disabled="busy" /></div>
      </form>
      <p class="pc-hint">{{ t("tech.sources.license") }}</p>
    </template>
  </div>
</template>

<style scoped lang="scss">
.sources {
  &__actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }

  &__limits {
    max-width: 420px;
  }
}
</style>
