<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import {
  fetchCampaign,
  fetchLLM,
  fetchRecipients,
  retryCampaign,
  type Campaign,
  type Recipients,
} from '../api'
import ConditionList from '../components/ConditionList.vue'
import RecipientNumbers from '../components/RecipientNumbers.vue'

// How often a campaign that is being prepared is read again.
const pollMillis = 1000

const id = String(useRoute().params.id)
const campaign = ref<Campaign>()
const recipients = ref<Recipients>()
const examples = ref<string[]>([])
const error = ref('')
const countError = ref('')
const retrying = ref(false)

let timer: ReturnType<typeof setTimeout> | undefined
let left = false

// Each state that asks the marketer to write the brief again.
const rewrite = ['question', 'unsupported', 'not_recognized']

async function load() {
  clearTimeout(timer)
  try {
    campaign.value = await fetchCampaign(id)
    error.value = ''
  } catch (e) {
    error.value = (e as Error).message
  }
  if (left) return
  // Also after a lost answer: the last thing known is that it is being prepared.
  if (campaign.value?.state === 'preparing') {
    timer = setTimeout(load, pollMillis)
    return
  }
  if (campaign.value?.state === 'ready') await count()
  if (campaign.value?.state === 'not_recognized') {
    examples.value = await fetchLLM().then(
      (llm) => llm.examples ?? [],
      () => [],
    )
  }
}

async function count() {
  countError.value = ''
  try {
    recipients.value = await fetchRecipients(id)
  } catch (e) {
    countError.value = (e as Error).message
  }
}

async function retry() {
  retrying.value = true
  let refused = ''
  try {
    await retryCampaign(id)
  } catch (e) {
    refused = (e as Error).message
  }
  recipients.value = undefined
  await load()
  if (refused) error.value = refused
  retrying.value = false
}

onUnmounted(() => {
  left = true
  clearTimeout(timer)
})

void load()
</script>

<template>
  <p><RouterLink to="/">← Kampanyalar</RouterLink></p>
  <p v-if="error" role="alert">{{ error }}</p>
  <p v-if="!campaign && !error">Yükleniyor…</p>
  <template v-if="campaign">
    <h2>Kampanya {{ campaign.id }}</h2>
    <blockquote>{{ campaign.brief }}</blockquote>
    <p>
      Durum: <strong>{{ campaign.state_text }}</strong>
    </p>
    <p v-if="campaign.state === 'preparing'">Segment hazırlanıyor…</p>
    <p v-if="campaign.message">{{ campaign.message }}</p>
    <p v-if="rewrite.includes(campaign.state)">Brief'i değiştirip yeni bir kampanya oluşturun.</p>
    <ul v-if="campaign.state === 'not_recognized'">
      <li v-for="example in examples" :key="example">{{ example }}</li>
    </ul>
    <button v-if="campaign.can_retry" type="button" :disabled="retrying" @click="retry">Tekrar dene</button>

    <template v-if="campaign.conditions">
      <h3>Koşullar</h3>
      <ul data-test="conditions">
        <ConditionList :condition="campaign.conditions" />
      </ul>
      <p v-if="countError" role="alert">{{ countError }}</p>
      <RecipientNumbers v-else-if="recipients" :recipients="recipients" />
      <p v-else>Kişi sayısı hesaplanıyor…</p>
    </template>
  </template>
</template>

<style scoped>
blockquote {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
