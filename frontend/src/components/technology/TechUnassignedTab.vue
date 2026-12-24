<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { type AssignmentInput, technologyApi, type TechProductDTO, type UnassignedDTO } from "@/api/technology";
import ProductPicker from "@/components/technology/ProductPicker.vue";
import { HButton, HTable, HTag } from "@/components/ui";
import { useAction } from "@/composables/useAction";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const authStore = useAuthStore();
const { busy, error, status, run } = useAction();

const items = ref<UnassignedDTO[]>([]);
const total = ref(0);
const selected = ref<string[]>([]);
/** Entries waiting for a choice in the dialog. */
const picking = ref<UnassignedDTO[]>([]);

const keyOf = (item: UnassignedDTO) => JSON.stringify([item.name, item.vendor, item.package_type]);
const selection = computed(() => items.value.filter((item) => selected.value.includes(keyOf(item))));

async function load(token: string, more = false) {
  const page = await technologyApi.unassigned(token, { limit: 50, offset: more ? items.value.length : 0 });
  items.value = more ? [...items.value, ...page.items] : page.items;
  total.value = page.total;
}
onMounted(() => run((token) => load(token)));

function assign(entries: UnassignedDTO[], target: Pick<AssignmentInput, "product_id" | "ignored">) {
  picking.value = [];
  return run(async (token) => {
    await technologyApi.assign(
      token,
      entries.map((e) => ({ name: e.name, vendor: e.vendor, package_type: e.package_type, ...target })),
    );
    selected.value = [];
    await load(token);
  }, t("tech.assigned"));
}
const onPicked = (product: TechProductDTO) => assign(picking.value, { product_id: product.id });
</script>

<template>
  <div class="pc-page">
    <p class="pc-hint">{{ t("tech.unassignedHint") }}</p>
    <div v-if="selection.length > 0" class="pc-toolbar">
      <HButton :label="t('tech.assignSelected', { count: selection.length }, selection.length)" :disabled="busy" @click="picking = selection" />
      <HButton
        :label="t('tech.ignoreSelected', { count: selection.length }, selection.length)"
        variant="secondary"
        :disabled="busy"
        @click="assign(selection, { ignored: true })"
      />
    </div>
    <p v-if="status" class="pc-alert pc-alert--ok" role="status">{{ status }}</p>
    <p v-if="error" class="pc-alert pc-alert--err" role="alert">{{ error }}</p>
    <HTable :is-empty="items.length === 0 && !busy">
      <template #head>
        <tr>
          <th v-if="authStore.canEdit"><span class="pc-sr-only">{{ t("admin.colActions") }}</span></th>
          <th>{{ t("tech.name") }}</th>
          <th>{{ t("tech.versions") }}</th>
          <th>{{ t("tech.type") }}</th>
          <th>{{ t("tech.assets") }}</th>
          <th v-if="authStore.canEdit">{{ t("tech.assignTo") }}</th>
        </tr>
      </template>
      <tr v-for="item in items" :key="keyOf(item)">
        <td v-if="authStore.canEdit">
          <input v-model="selected" type="checkbox" :value="keyOf(item)" :aria-label="t('tech.selectRow', { name: item.name })" />
        </td>
        <td>
          <strong>{{ item.name }}</strong>
          <div v-if="item.vendor" class="pc-muted">{{ item.vendor }}</div>
        </td>
        <td class="pc-mono">{{ item.versions.slice(0, 4).join(", ") }}{{ item.versions.length > 4 ? " …" : "" }}</td>
        <td><HTag v-if="item.package_type" :label="item.package_type" /></td>
        <td>{{ item.asset_count }}</td>
        <td v-if="authStore.canEdit">
          <div class="unassigned__actions">
            <HButton
              v-for="s in item.suggestions"
              :key="s.id"
              :label="s.name"
              variant="secondary"
              size="sm"
              :disabled="busy"
              @click="assign([item], { product_id: s.id })"
            />
            <HButton :label="`${t('tech.pickProduct')}…`" variant="ghost" size="sm" :disabled="busy" @click="picking = [item]" />
            <HButton :label="t('tech.ignore')" variant="ghost" size="sm" :disabled="busy" @click="assign([item], { ignored: true })" />
          </div>
        </td>
      </tr>
      <template #empty>
        <p class="pc-empty pc-empty__text">{{ t("tech.unassignedNone") }}</p>
      </template>
    </HTable>
    <div v-if="items.length < total">
      <HButton
        :label="t('inventory.loadMoreChildren', { loaded: items.length, total })"
        variant="secondary"
        size="sm"
        :loading="busy"
        @click="run((token) => load(token, true))"
      />
    </div>
    <ProductPicker v-if="picking.length > 0" :query="picking.length === 1 ? picking[0].name : ''" @close="picking = []" @select="onPicked" />
  </div>
</template>

<style scoped lang="scss">
.unassigned__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
}
</style>
