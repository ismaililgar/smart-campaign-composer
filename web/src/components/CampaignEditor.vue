<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Campaign, Texts } from '../api'
import { counted, limits } from '../texts'

// Lives from the start of the editing to its end, so version is the one the
// marketer started from: with a later one a save would pass over the text of
// another tab.
const props = defineProps<{ campaign: Campaign; sending: boolean }>()
const emit = defineEmits<{ save: [version: number, texts: Partial<Texts>]; close: [] }>()

const version = props.campaign.version!
const channels = { ...props.campaign.channels! }
const { sms, subject, body } = props.campaign.content!
const typed = ref<Partial<Texts>>({
  ...(channels.sms && { sms }),
  ...(channels.email && { subject, body }),
})

const fields = (Object.keys(typed.value) as (keyof Texts)[]).map((name) => ({
  name,
  label: { sms: 'SMS (tek satır)', subject: 'E-posta konusu', body: 'E-posta metni' }[name],
  rows: { sms: 3, subject: 1, body: 8 }[name],
}))

const conflict = computed(() => props.campaign.version !== version || !!props.campaign.approved)
// What was typed is stored, whether its answer arrived or not.
watch(
  () => props.campaign,
  ({ content, version: now }) => {
    if (now !== version && fields.every(({ name }) => content?.[name] === typed.value[name])) emit('close')
  },
)

function save() {
  if (!conflict.value) emit('save', version, { ...typed.value })
}
</script>

<template>
  <form @submit.prevent="save">
    <h4>Metni düzenle</h4>
    <p class="note">Değişkenler: {{ '\{\{first_name\}\}' }}, {{ '\{\{last_name\}\}' }}, {{ '\{\{city\}\}' }}</p>
    <label v-for="field in fields" :key="field.name">
      {{ field.label }}
      <textarea v-model="typed[field.name]" :rows="field.rows" :data-test="`edit-${field.name}`"></textarea>
      <small :data-test="`count-${field.name}`">
        {{ counted(typed[field.name]!, limits[field.name]) }}; değişkenler kişiye göre uzar
      </small>
    </label>
    <p v-if="conflict" class="warning" data-test="conflict">
      Kampanya siz yazarken değişti; bu metin kaydedilemez. Kayıtlı metin aşağıda. Gerekirse yazdığınızı
      kopyalayın, vazgeçip yeniden düzenleyin.
    </p>
    <p v-else class="note" data-test="unsaved">Kaydedilmemiş metin onaylanamaz: önce kaydedin ya da vazgeçin.</p>
    <button type="submit" class="main" data-test="save" :disabled="sending || conflict" @click.prevent="save">Kaydet</button>
    <button type="button" data-test="give-up" :disabled="sending" @click="emit('close')">Vazgeç</button>
  </form>
</template>

<style scoped>
form {
  margin: 1rem 0;
  padding: 1rem;
  border: 1px solid var(--line);
  border-radius: 6px;
}
h4 {
  margin-top: 0;
  color: var(--ink);
  font-size: 1rem;
}
label {
  display: block;
  margin: 0.75rem 0;
}
</style>
