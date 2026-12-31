<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import {
  ApiError,
  answerQuestions,
  approveCampaign,
  fetchCampaign,
  fetchLLM,
  fetchPreview,
  fetchRecipients,
  followTexts,
  produceContent,
  retryCampaign,
  saveChannels,
  saveTexts,
  stopCampaign,
  watchSending,
  type Answer,
  type Campaign,
  type Channels,
  type Preview,
  type Recipients,
  type Texts,
} from '../api'
import CampaignContent from '../components/CampaignContent.vue'
import CampaignQuestions from '../components/CampaignQuestions.vue'
import ConditionList from '../components/ConditionList.vue'
import DifferenceList from '../components/DifferenceList.vue'
import RecipientNumbers from '../components/RecipientNumbers.vue'
import { llmName, toneOf } from '../texts'

// How often a campaign that is being prepared is read again, and one that is
// being sent if it cannot be watched.
const pollMillis = 1000
// A summary comes every second; after this long without one the connection
// counts as lost: a server that stands still causes no error in the browser.
const silentMillis = 5000

const id = String(useRoute().params.id)
const campaign = ref<Campaign>()
const recipients = ref<Recipients>()
const examples = ref<string[]>([])
const error = ref('')
const countError = ref('')
const preview = ref<Preview>()
const previewError = ref('')
// A change is being sent, or what came of it is being read.
const sending = ref(false)

let timer: ReturnType<typeof setTimeout> | undefined
let left = false
let reads = 0
// Reads that found the segment without its text. The server waits at most 5 s
// for the database before the text begins.
let startingReads = 0
const maxStartingReads = 10
// An approval, a stop or an answer was tried and the campaign has not been read since: what
// is shown may be out of date.
const unread = ref(false)
type Action = 'approval' | 'stop' | 'answers'
// The round the last answers were for.
let answeredRound = 0
// Why the last action failed, if that has to outlast later reads: the server
// refused it, or an approval, a stop or answers got no answer.
const failure = ref<{ error: ApiError; action?: Action }>()
const failureText = computed(() => {
  if (!failure.value) return ''
  const { error: e, action } = failure.value
  // Whoever stopped it, what was wished for has happened.
  if (action === 'stop' && campaign.value?.progress?.stopped) return ''
  // Answers whose round is closed have arrived.
  if (action === 'answers' && !e.refused && campaign.value?.questions?.round !== answeredRound) {
    return ''
  }
  // Without a no the request may have been taken: that it was not is said only
  // of a campaign that was read and does not show it.
  const taken = action === 'approval' && campaign.value?.approved
  return e.refused || !(unread.value || taken) ? e.message : ''
})

// The texts as far as they are written, unchecked.
const live = ref<Texts>()
let stopFollowing: (() => void) | undefined
function follow() {
  if (campaign.value?.content?.state !== 'running') {
    stopFollowing?.()
    stopFollowing = undefined
    live.value = undefined
    return
  }
  // A stream that ended is opened again by the next read, if still needed.
  stopFollowing ??= followTexts(
    id,
    (texts) => (live.value = texts),
    () => (stopFollowing = undefined),
  )
}

// The sending is watched over a stream while messages wait. A browser has six
// connections to a server for all its tabs, and each stream holds one, so a tab
// nobody looks at has none.
let stopWatching: (() => void) | undefined
let silence: ReturnType<typeof setTimeout> | undefined
// When the numbers on the screen came, and whether newer ones should have.
const heardAt = ref(new Date())
const cutOff = ref(false)
const unsent = () => campaign.value?.progress?.completed === false

function unwatch() {
  stopWatching?.()
  stopWatching = undefined
  clearTimeout(silence)
}

function heard() {
  heardAt.value = new Date()
  cutOff.value = false
}

// watch says whether the campaign needs no reads: it is watched, or not shown.
function watch(): boolean {
  if (document.hidden) return true
  unwatch()
  stopWatching = watchSending(
    id,
    (summary) => {
      campaign.value = { ...campaign.value!, ...summary }
      heard()
      expectSummary()
    },
    unwatch,
    () => {
      unwatch()
      cutOff.value = true
      timer = setTimeout(load, pollMillis)
    },
  )
  if (stopWatching) expectSummary()
  return !!stopWatching
}

function expectSummary() {
  clearTimeout(silence)
  silence = setTimeout(() => {
    cutOff.value = true
    watch()
  }, silentMillis)
}

function shownOrHidden() {
  // During a change, and while it is not known what became of one, the page reads.
  if (!unsent() || sending.value || unread.value) return
  clearTimeout(timer)
  if (document.hidden) unwatch()
  else if (!stopWatching && !watch()) void load()
}
document.addEventListener('visibilitychange', shownOrHidden)

// States from which the marketer may start over with the same brief.
const reusable = ['question', 'unsupported', 'not_recognized', 'rewrite', 'failed']

// A question that can be answered does not ask for a new brief.
const advises = computed(() => {
  const state = campaign.value?.state
  if (state === 'question') return !campaign.value?.questions
  return state === 'unsupported' || state === 'not_recognized'
})

async function load() {
  clearTimeout(timer)
  const before = campaign.value?.state
  const read = ++reads
  try {
    const answer = await fetchCampaign(id)
    // A read that was asked for before a later one says what is no longer so.
    if (read !== reads) return
    campaign.value = answer
    error.value = ''
    unread.value = false
    heard()
  } catch (e) {
    if (read !== reads) return
    error.value = (e as Error).message
  }
  if (left) return
  follow()
  // Read again until it is known what became of the request, and offer no approval.
  if (unread.value) {
    preview.value = undefined
    timer = setTimeout(load, pollMillis)
    return
  }
  // Also after a lost answer: the last thing known is that it is being prepared.
  if (campaign.value?.state === 'preparing') {
    timer = setTimeout(load, pollMillis)
    return
  }
  if (campaign.value?.state === 'ready') {
    // An approved campaign has its own numbers, not those of today.
    if (!campaign.value.approved) await count()
    await readPreview()
    // The content starts right after the segment is ready, maybe not yet, and
    // may never start.
    if (before !== 'ready') startingReads = 0
    const starting = campaign.value.content?.state === 'none' && startingReads++ < maxStartingReads
    // Until every message is final. After a read that failed the campaign is
    // read again first, which also tells why.
    const watched = !left && unsent() && !error.value && watch()
    if (!left && !watched && (starting || unsent() || campaign.value.content?.state === 'running')) {
      timer = setTimeout(load, pollMillis)
    }
  }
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

// readPreview reads what an approval would do, if there can be one now. What was
// read before is dropped: it may belong to an earlier version.
async function readPreview() {
  preview.value = undefined
  previewError.value = ''
  const c = campaign.value
  if (!c?.content || c.content.state === 'running' || c.approved) return
  try {
    preview.value = await fetchPreview(id)
  } catch (e) {
    previewError.value = (e as Error).message
  }
}

// change sends a request that changes the campaign and reads what is stored,
// whether it was taken, refused or its answer lost. taken says of what was read
// that the change is in it, so that a lost answer is no failure.
async function change(request: () => Promise<void>, action?: Action, taken = () => false) {
  if (sending.value) return
  sending.value = true
  // What the stream still says may be older than the answer to the change.
  unwatch()
  failure.value = undefined
  let failed: ApiError | undefined
  try {
    await request()
  } catch (e) {
    failed = e as ApiError
  }
  const lasting = action || failed?.refused
  if (failed && lasting) failure.value = { error: failed, action }
  await load()
  if (failed && !lasting && !taken()) error.value = failed.message
  sending.value = false
}

const retry = () =>
  change(async () => {
    try {
      await retryCampaign(id)
    } finally {
      recipients.value = undefined
    }
  })

const produce = () => change(() => produceContent(id, campaign.value!.version!))

const choose = (channels: Channels) =>
  change(() => saveChannels(id, campaign.value!.version!, channels))

const save = (version: number, texts: Partial<Texts>) =>
  change(
    () => saveTexts(id, version, texts),
    undefined,
    () =>
      campaign.value!.version !== version &&
      Object.entries(texts).every(([name, text]) => campaign.value!.content?.[name as keyof Texts] === text),
  )

const approve = () =>
  change(async () => {
    try {
      await approveCampaign(
        id,
        campaign.value!.version!,
        preview.value!.list,
        preview.value!.repeats.map((repeat) => repeat.id),
      )
    } finally {
      unread.value = true
    }
  }, 'approval')

const answer = (round: number, answers: Answer[]) => {
  if (sending.value) return
  answeredRound = round
  return change(async () => {
    try {
      await answerQuestions(id, round, answers)
    } finally {
      unread.value = true
    }
  }, 'answers')
}

const stop = () =>
  change(async () => {
    try {
      const progress = await stopCampaign(id)
      // True at once, also if the read that follows is lost.
      campaign.value = { ...campaign.value!, progress }
    } finally {
      unread.value = true
    }
  }, 'stop')

onUnmounted(() => {
  left = true
  stopFollowing?.()
  unwatch()
  document.removeEventListener('visibilitychange', shownOrHidden)
  clearTimeout(timer)
})

void load()
</script>

<template>
  <p><RouterLink to="/">← Kampanyalar</RouterLink></p>
  <p v-if="failureText" role="alert" class="failure">{{ failureText }}</p>
  <p v-if="error" role="alert" class="failure">{{ error }}</p>
  <p v-if="!campaign && !error">Yükleniyor…</p>
  <template v-if="campaign">
    <section class="card">
      <div class="head">
        <h2>Kampanya {{ campaign.id }}</h2>
        <p>
          Durum: <strong class="state" :class="toneOf(campaign.state_text)">{{ campaign.state_text }}</strong>
        </p>
      </div>
      <blockquote>{{ campaign.brief }}</blockquote>
      <p v-if="campaign.state === 'preparing'">Segment hazırlanıyor…</p>
      <p v-if="campaign.message" class="warning" :class="toneOf(campaign.state_text)">{{ campaign.message }}</p>
      <p v-if="advises">Brief'i değiştirip yeni bir kampanya oluşturun.</p>
      <ul v-if="campaign.state === 'not_recognized'">
        <li v-for="example in examples" :key="example">{{ example }}</li>
      </ul>
      <button v-if="campaign.can_retry" type="button" :class="{ main: !advises }" :disabled="sending" @click="retry">Tekrar dene</button>
      <p v-if="reusable.includes(campaign.state)">
        <RouterLink data-test="reuse" :to="`/?from=${campaign.id}`">Bu brief'le yeni kampanya</RouterLink>
      </p>
    </section>

    <section v-if="campaign.answered?.length" class="card">
      <h3>Cevaplar</h3>
      <ul data-test="answered">
        <li v-for="(item, i) in campaign.answered" :key="i">
          {{ item.question }} <strong>{{ item.answer }}</strong>
          {{ item.typed ? '(yazdınız)' : '(seçenek)' }}
        </li>
      </ul>
    </section>

    <CampaignQuestions
      class="card"
      v-if="campaign.state === 'question' && campaign.questions"
      :key="campaign.questions.round"
      :questions="campaign.questions"
      :answered="campaign.answered"
      :sending="sending"
      @answer="answer"
    />

    <section v-if="campaign.settings || campaign.conditions" class="card">
      <ul v-if="campaign.settings" class="settings" data-test="settings">
        <li v-for="setting in campaign.settings" :key="setting.name">
          {{ setting.name }}: {{ setting.value }}{{ setting.default ? ' (varsayılan)' : '' }}
        </li>
      </ul>

      <template v-if="campaign.conditions">
        <h3>Koşullar</h3>
        <ul data-test="conditions">
          <ConditionList :condition="campaign.conditions" />
        </ul>
        <DifferenceList
          v-if="campaign.differences?.length"
          :differences="campaign.differences"
          data-test="differences"
        />
        <p v-if="campaign.segment_by" class="note" data-test="segment-by">
          Koşulları hazırlayan: {{ llmName(campaign.segment_by) }}
        </p>
        <p v-if="!campaign.approved" class="note" data-test="segment-hint">
          Koşullar burada düzenlenemez. Değiştirmek için
          <RouterLink :to="`/?from=${campaign.id}`">brief'i değiştirip yeni bir kampanya</RouterLink> oluşturun.
        </p>
        <template v-if="!campaign.approved">
          <p v-if="countError" role="alert">{{ countError }}</p>
          <RecipientNumbers v-else-if="recipients" :recipients="recipients" />
          <p v-else>Kişi sayısı hesaplanıyor…</p>
        </template>
      </template>
    </section>

    <template v-if="campaign.content">
      <p v-if="previewError" role="alert">{{ previewError }}</p>
      <CampaignContent
        :campaign="campaign"
        :preview="preview"
        :sending="sending"
        :live="live"
        :stale-since="unsent() && (cutOff || error) ? heardAt : undefined"
        @save="save"
        @produce="produce"
        @choose="choose"
        @approve="approve"
        @stop="stop"
      />
    </template>
  </template>
</template>

<style scoped>
/* It stays in sight: the button that was refused may be far down the page. */
.failure {
  position: sticky;
  top: 0.5rem;
  z-index: 1;
}
.settings {
  margin-bottom: 1.25rem;
  padding: 0;
  color: var(--soft);
  list-style: none;
}
</style>
