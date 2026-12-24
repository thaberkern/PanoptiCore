<script setup lang="ts">
import type { TechLevel } from "@/api/technology";
import { HTag } from "@/components/ui";
import { levelColor, riskText } from "@/utils/technology";

defineProps<{ level: TechLevel; accepted?: boolean; prefix?: string }>();
</script>

<template>
  <HTag
    :label="(prefix ? `${prefix}: ` : '') + riskText({ level, accepted: Boolean(accepted) })"
    :color="accepted ? 'neutral' : levelColor(level)"
  />
</template>
