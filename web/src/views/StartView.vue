<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { createCampaign, fetchCampaigns, fetchLLM, type CampaignSummary, type LLMInfo } from '../api'
import HomeView from './HomeView.vue'

const router = useRouter()
const llm = ref<LLMInfo>()
const campaigns = ref<CampaignSummary[]>()
const listError = ref('')
const brief = ref('')
const sending = ref(false)
const sendError = ref('')

async function load() {
  // Without it only the notice about the mock is missing.
  fetchLLM().then(
    (info) => (llm.value = info),
    () => {},
  )
  await loadCampaigns()
}

let readsStarted = 0
let readShown = 0

// loadCampaigns never replaces the list with the answer of an older read, and a
// read that fails leaves a list that is already shown.
async function loadCampaigns() {
  const read = ++readsStarted
  try {
    const list = await fetchCampaigns()
    if (read < readShown) return
    readShown = read
    campaigns.value = list
    listError.value = ''
  } catch (error) {
    if (!campaigns.value && read === readsStarted) listError.value = (error as Error).message
  }
}

// The text last sent and its key: the same text sent again may already be
// stored. Only opening the page anew forgets it.
let lastSent: { brief: string; key: string } | undefined

async function send() {
  sending.value = true
  sendError.value = ''
  try {
    const text = brief.value
    if (lastSent?.brief !== text) lastSent = { brief: text, key: crypto.randomUUID() }
    const id = await createCampaign(text, lastSent.key)
    await router.push(`/campaigns/${id}`)
  } catch (error) {
    sendError.value = (error as Error).message
    // The brief may be stored although its answer was lost.
    void loadCampaigns()
  } finally {
    sending.value = false
  }
}

void load()
</script>

<template>
  <HomeView />

  <h2>Yeni kampanya</h2>
  <div v-if="llm?.mock" class="notice">
    <p>Mock LLM kullanılıyor: yalnızca bazı kalıpları anlar. Örnek brief'ler:</p>
    <ul>
      <li v-for="example in llm.examples" :key="example">{{ example }}</li>
    </ul>
  </div>
  <form @submit.prevent="send">
    <label for="brief">Brief</label>
    <textarea id="brief" v-model="brief" rows="4"></textarea>
    <p v-if="sendError" role="alert">{{ sendError }}</p>
    <button type="submit" :disabled="sending">Gönder</button>
  </form>

  <h2>Kampanyalar</h2>
  <p v-if="listError" role="alert">{{ listError }}</p>
  <p v-else-if="!campaigns">Yükleniyor…</p>
  <p v-else-if="campaigns.length === 0">Henüz kampanya yok.</p>
  <ul v-else>
    <li v-for="campaign in campaigns" :key="campaign.id" data-test="campaign">
      <RouterLink :to="`/campaigns/${campaign.id}`">Kampanya {{ campaign.id }}</RouterLink>
      ({{ campaign.state_text }}): {{ campaign.brief }}
    </li>
  </ul>
</template>

<style scoped>
textarea {
  box-sizing: border-box;
  display: block;
  width: 100%;
}
.notice {
  border-left: 4px solid #888;
  padding-left: 1rem;
}
</style>
