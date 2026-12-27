<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Campaign, Channels, Preview } from '../api'

const props = defineProps<{ campaign: Campaign; preview?: Preview; sending: boolean }>()
const emit = defineEmits<{ produce: []; choose: [channels: Channels] }>()

const content = computed(() => props.campaign.content!)
const running = computed(() => content.value.state === 'running')

// The switches show what is stored: after every read, also of an unchanged one.
const chosen = ref<Channels>({ sms: true, email: true })
watch(
  () => props.campaign,
  (campaign) => (chosen.value = { ...campaign.channels! }),
  { immediate: true },
)

const stored = computed(() => props.campaign.channels!)
const written = computed(
  () =>
    (stored.value.sms && content.value.sms !== '') ||
    (stored.value.email && content.value.body !== ''),
)
const earlier = computed(() => written.value && content.value.state !== 'ready')
const produceText = computed(() =>
  written.value || content.value.problem ? 'Yeniden üret' : 'İçerik üret',
)

const number = (n: number) => n.toLocaleString('tr-TR')
const approveText = computed(() => {
  const counts = []
  if (stored.value.sms) counts.push(`${number(props.preview!.selected.sms)} SMS`)
  if (stored.value.email) counts.push(`${number(props.preview!.selected.email)} e-posta`)
  return `Onayla: ${counts.join(', ')}`
})
</script>

<template>
  <h3>İçerik</h3>
  <p>
    <label>
      <input
        v-model="chosen.sms"
        type="checkbox"
        data-test="channel-sms"
        :disabled="running || sending"
        @change="emit('choose', { ...chosen })"
      />
      SMS
    </label>
    <label>
      <input
        v-model="chosen.email"
        type="checkbox"
        data-test="channel-email"
        :disabled="running || sending"
        @change="emit('choose', { ...chosen })"
      />
      E-posta
    </label>
  </p>

  <p v-if="running">{{ written ? 'Yeni metin hazırlanıyor…' : 'Metin hazırlanıyor…' }}</p>
  <p v-if="content.problem" role="alert" data-test="content-problem">{{ content.problem }}</p>
  <template v-if="written">
    <p v-if="earlier"><strong>Önceki metin</strong></p>
    <template v-if="stored.sms">
      <h4>SMS</h4>
      <p class="text" data-test="sms">{{ content.sms }}</p>
    </template>
    <template v-if="stored.email">
      <h4>E-posta konusu</h4>
      <p class="text" data-test="subject">{{ content.subject }}</p>
      <h4>E-posta metni</h4>
      <p class="text" data-test="body">{{ content.body }}</p>
    </template>
  </template>
  <ul v-if="content.warnings.length" data-test="warnings">
    <li v-for="warning in content.warnings" :key="warning">{{ warning }}</li>
  </ul>
  <p>
    <button type="button" data-test="produce" :disabled="running || sending" @click="emit('produce')">
      {{ produceText }}
    </button>
  </p>

  <p v-if="preview">
    <button type="button" data-test="approve" :disabled="running || sending">{{ approveText }}</button>
  </p>
</template>

<style scoped>
label {
  margin-right: 1rem;
}
.text {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
