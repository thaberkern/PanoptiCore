<script setup lang="ts">
import { useI18n } from "vue-i18n";
import type { TechCauseDTO } from "@/api/technology";
import { supportText } from "@/utils/technology";

/** Technology that determines a level, with the way to the component using it. */
defineProps<{ cause: TechCauseDTO }>();
const { t } = useI18n();
</script>

<template>
  <div>
    {{
      cause.kind === "vulnerability"
        ? t("tech.causeVulnerability", { product: cause.product, version: cause.version, id: cause.vulnerability ?? "" })
        : t("tech.causeSupport", { product: cause.product, version: cause.version, end: supportText(cause.support_end) })
    }}
    <span v-if="cause.path.length > 1" class="pc-muted">{{ t("tech.via", { path: cause.path.slice(1).join(" → ") }) }}</span>
  </div>
</template>
