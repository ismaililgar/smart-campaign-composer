<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { createCampaign, fetchCampaign, fetchCampaigns, fetchLLM, type CampaignSummary, type LLMInfo } from '../api'
import { toneOf } from '../texts'
import HomeView from './HomeView.vue'

const router = useRouter()
const from = useRoute().query.from
const llm = ref<LLMInfo>()
const campaigns = ref<CampaignSummary[]>()
const listError = ref('')
const brief = ref('')
const sending = ref(false)
const sendError = ref('')
const fromError = ref('')
// The example that would replace the marketer's own text at a second click.
const replacing = ref<string>()
watch(brief, () => (replacing.value = undefined))

// readFrom fills in the brief of an earlier campaign; nothing is sent.
async function readFrom(id: string) {
  try {
    const campaign = await fetchCampaign(id)
    // What was typed in the meantime stays.
    if (brief.value === '') brief.value = campaign.brief
  } catch (error) {
    fromError.value = (error as Error).message
  }
}

function useExample(example: string) {
  const own = brief.value.trim() !== '' && !llm.value?.examples?.includes(brief.value)
  if (own && replacing.value !== example) replacing.value = example
  else brief.value = example
}

async function load() {
  if (typeof from === 'string') void readFrom(from)
  // Without it only the notice about the mock and the examples are missing.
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
  } finally {
    readLater()
  }
}

// The list is read again while a campaign in it is being prepared or sent and
// somebody looks at it.
const rereadMillis = 5000
let timer: ReturnType<typeof setTimeout> | undefined
let left = false
const changing = () => !!campaigns.value?.some((c) => c.state === 'preparing' || c.sending)

function readLater() {
  clearTimeout(timer)
  if (!left && !document.hidden && changing()) timer = setTimeout(loadCampaigns, rereadMillis)
}

function shownOrHidden() {
  clearTimeout(timer)
  if (!document.hidden && changing()) void loadCampaigns()
}
document.addEventListener('visibilitychange', shownOrHidden)
onUnmounted(() => {
  left = true
  clearTimeout(timer)
  document.removeEventListener('visibilitychange', shownOrHidden)
})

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

  <section class="card">
    <h2>Yeni kampanya</h2>
    <div v-if="llm?.mock || llm?.examples?.length" class="notice">
      <p v-if="llm.mock">Mock LLM kullanılıyor: yalnızca bazı kalıpları anlar.</p>
      <template v-if="llm.examples?.length">
        <p>Örnek brief'ler:</p>
        <ul>
          <li v-for="example in llm.examples" :key="example">
            <button type="button" data-test="example" @click="useExample(example)">{{ example }}</button>
          </li>
        </ul>
        <p v-if="replacing" role="status">
          Yazdığınız metin silinecek; değiştirmek için yeniden tıklayın.
        </p>
      </template>
    </div>
    <p v-if="fromError" role="alert">{{ fromError }}</p>
    <form @submit.prevent="send">
      <label for="brief">Brief</label>
      <textarea id="brief" v-model="brief" rows="4"></textarea>
      <p v-if="sendError" role="alert">{{ sendError }}</p>
      <button type="submit" class="main" :disabled="sending">Gönder</button>
    </form>
  </section>

  <section class="card">
    <h2>Kampanyalar</h2>
    <p v-if="listError" role="alert">{{ listError }}</p>
    <p v-else-if="!campaigns">Yükleniyor…</p>
    <p v-else-if="campaigns.length === 0">Henüz kampanya yok.</p>
    <ul v-else class="campaigns">
      <li v-for="campaign in campaigns" :key="campaign.id" data-test="campaign">
        <RouterLink :to="`/campaigns/${campaign.id}`">Kampanya {{ campaign.id }}</RouterLink>
        <span class="unseen">(</span
        ><span class="state" :class="toneOf(campaign.state_text)">{{ campaign.state_text }}</span
        ><span class="unseen">):</span>
        <span class="brief">{{ campaign.brief }}</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.notice {
  margin-bottom: 1.25rem;
}
.notice ul {
  padding: 0;
  list-style: none;
}
.notice button {
  width: 100%;
  margin: 0 0 0.5rem;
  font-weight: 400;
  text-align: left;
}
label {
  font-weight: 600;
}
.campaigns {
  padding: 0;
  list-style: none;
}
.campaigns li {
  position: relative;
  padding: 0.75rem 0;
  border-top: 1px solid var(--line);
}
.campaigns a {
  margin-right: 0.5rem;
  font-weight: 600;
}
.brief {
  display: block;
  overflow-wrap: anywhere;
}
</style>
