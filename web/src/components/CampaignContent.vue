<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { Campaign, Channels, Preview, Texts } from '../api'
import { counted, limits, llmName } from '../texts'
import CampaignEditor from './CampaignEditor.vue'
import DifferenceList from './DifferenceList.vue'
import SendingNumbers from './SendingNumbers.vue'

const props = defineProps<{
  campaign: Campaign
  preview?: Preview
  sending: boolean
  live?: Texts
  // When the numbers of the sending came, if newer ones are missing.
  staleSince?: Date
}>()
const emit = defineEmits<{
  produce: []
  save: [version: number, texts: Partial<Texts>]
  choose: [channels: Channels]
  approve: []
  stop: []
}>()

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
// What was approved is the text of the campaign, however a later production ended.
const earlier = computed(
  () => !props.campaign.approved && written.value && content.value.state !== 'ready',
)
// Who wrote the stored texts, for the marketer to judge them by.
const writer = computed(() => {
  const { by, typed } = content.value
  if (by) return `Metinleri yazan: ${llmName(by)}${typed ? ', sonra elle düzenlendi' : ''}`
  return typed ? 'Metinler elle yazıldı' : ''
})
const produceText = computed(() =>
  written.value || content.value.problem ? 'Yeniden üret' : 'İçerik üret',
)

// While a text is edited nothing else is changed or approved: the marketer
// would take what they typed for what is stored.
const editing = ref(false)

// A text typed by hand is lost with a new production, so it is asked first.
const askingProduce = ref(false)
function askProduce() {
  if (content.value.typed) askingProduce.value = true
  else emit('produce')
}
function confirmProduce() {
  askingProduce.value = false
  emit('produce')
}

// A confirmation is of the repeats that were shown, so every read takes it back.
const confirmed = ref(false)
watch(
  () => props.preview,
  () => (confirmed.value = false),
)

const number = (n: number) => n.toLocaleString('tr-TR')
const approveText = computed(() => {
  const counts = []
  if (stored.value.sms) counts.push(`${number(props.preview!.selected.sms)} SMS`)
  if (stored.value.email) counts.push(`${number(props.preview!.selected.email)} e-posta`)
  return `Onayla: ${counts.join(', ')}`
})

const waiting = computed(() => {
  const p = props.campaign.progress
  return p ? p.queued + p.sending : 0
})

// What a stop can still cancel: also the uncertain messages that are still tried.
const unsettled = computed(() => waiting.value + (props.campaign.progress?.uncertain_open ?? 0))

// Stopping cannot be taken back, so it is asked first.
const stoppable = computed(() => {
  const p = props.campaign.progress
  return !!p && !p.completed && !p.stopped
})
const asking = ref(false)
const stopButton = ref<HTMLButtonElement>()
const noButton = ref<HTMLButtonElement>()
watch(stoppable, (now) => {
  if (!now) asking.value = false
})
async function ask(open: boolean) {
  asking.value = open
  await nextTick()
  const button = open ? noButton : stopButton
  button.value?.focus()
}
function confirmStop() {
  asking.value = false
  emit('stop')
}

// Where the messages stand. A state nobody is in is left out, but for those sent.
const progress = computed(() => {
  const p = props.campaign.progress
  if (!p) return ''
  const parts = [`${number(p.sent)} gönderildi`]
  // Of a stopped campaign it can take minutes to learn what became of a message.
  if (waiting.value) {
    const n = number(waiting.value)
    parts.push(p.stopped ? `${n} mesajın sonucu bekleniyor` : `${n} bekliyor`)
  }
  if (p.failed) parts.push(`${number(p.failed)} gönderilemedi`)
  if (p.skipped) parts.push(`${number(p.skipped)} izin olmadığı için atlandı`)
  if (p.uncertain) parts.push(`${number(p.uncertain)} belirsiz (ulaşıp ulaşmadığı bilinmiyor)`)
  if (p.cancelled) parts.push(`${number(p.cancelled)} iptal edildi`)
  let state = p.stopped ? 'Gönderim durduruluyor' : 'Gönderim sürüyor'
  if (p.completed) state = p.cancelled ? 'Gönderim durduruldu' : 'Gönderim tamamlandı'
  return `${state}: ${parts.join(', ')}.`
})

const time = (at: string) =>
  new Date(at).toLocaleString('tr-TR', { dateStyle: 'long', timeStyle: 'short' })

const fieldNames = { sms: 'SMS', subject: 'e-posta konusu', body: 'e-posta metni' }

const fieldTitles = { sms: 'SMS', subject: 'E-posta konusu', body: 'E-posta metni' }

// Why there is nothing to approve now; empty if there is.
const closed = computed(() => {
  const preview = props.preview
  if (!preview) return ''
  const { sms, email } = stored.value
  if (
    (sms && content.value.sms === '') ||
    (email && (content.value.subject === '' || content.value.body === ''))
  ) {
    return 'Açık olan her kanalın metni olmadan onaylanamaz. Önce içerik üretin.'
  }
  const long = Object.entries(preview.too_long).map(
    ([field, people]) =>
      `${fieldNames[field as keyof typeof fieldNames]} ${number(people)} kişi için sınırı aşıyor`,
  )
  if (long.length) return `Onaylanamaz: ${long.join(', ')}.`
  if ((sms ? preview.selected.sms : 0) + (email ? preview.selected.email : 0) === 0) {
    return 'Açık kanallardan mesaj alacak kimse yok.'
  }
  return ''
})
const unconfirmed = computed(() => !!props.preview?.repeats.length && !confirmed.value)
</script>

<template>
  <section class="card">
    <h3>İçerik</h3>
    <div v-if="campaign.approved" data-test="receipt">
      <p><strong>Onaylandı:</strong> {{ time(campaign.approved.approved_at) }}</p>
      <p>
        <span v-if="stored.sms">{{ number(campaign.approved.sms) }} SMS</span>
        <span v-if="stored.sms && stored.email">, </span>
        <span v-if="stored.email">{{ number(campaign.approved.email) }} e-posta</span>
        kuyruğa alındı.
      </p>
      <p v-if="staleSince" role="status" class="warning" data-test="stale">
        Bağlantı koptu, yeniden deneniyor. Son bilgi: {{ staleSince.toLocaleTimeString('tr-TR') }}
      </p>
      <p v-if="progress" data-test="progress">{{ progress }}</p>
      <SendingNumbers
        v-if="campaign.by_channel && campaign.progress"
        :numbers="campaign.by_channel"
        :channels="stored"
        :completed="campaign.progress.completed"
      />
      <template v-if="stoppable">
        <div
          v-if="asking"
          role="group"
          aria-labelledby="stop-question"
          class="warning"
          data-test="stop-question"
        >
          <p id="stop-question">
            Gönderim durdurulsun mu? Henüz sonuçlanmamış {{ number(unsettled) }} mesaj var; en çok bu kadarı
            iptal edilir. Sağlayıcının kabul ettiği mesajlar geri alınamaz; kesin yanıt alınamayanlar
            belirsiz kalır. Durdurulan gönderim yeniden başlatılamaz.
          </p>
          <button type="button" class="danger" data-test="stop-yes" :disabled="sending" @click="confirmStop">
            Evet, durdur
          </button>
          <button ref="noButton" type="button" data-test="stop-no" @click="ask(false)">Vazgeç</button>
        </div>
        <p v-else>
          <button
            ref="stopButton"
            type="button"
            class="danger"
            data-test="stop"
            :disabled="sending"
            @click="ask(true)"
          >
            Gönderimi durdur
          </button>
        </p>
      </template>
    </div>
    <p v-else>
      <label>
        <input
          v-model="chosen.sms"
          type="checkbox"
          data-test="channel-sms"
          :disabled="running || sending || editing"
          @change="emit('choose', { ...chosen })"
        />
        SMS
      </label>
      <label>
        <input
          v-model="chosen.email"
          type="checkbox"
          data-test="channel-email"
          :disabled="running || sending || editing"
          @change="emit('choose', { ...chosen })"
        />
        E-posta
      </label>
    </p>

    <CampaignEditor
      v-if="editing"
      :campaign="campaign"
      :sending="sending"
      @save="(version, texts) => emit('save', version, texts)"
      @close="editing = false"
    />

    <p v-if="running">{{ written ? 'Yeni metin hazırlanıyor…' : 'Metin hazırlanıyor…' }}</p>
    <div v-if="running && live" class="live" data-test="live">
      <p><strong>Yazılıyor, henüz denetlenmedi</strong></p>
      <template v-if="stored.sms">
        <h4>SMS</h4>
        <p class="text" data-test="live-sms">{{ live.sms }}</p>
      </template>
      <template v-if="stored.email">
        <h4>E-posta konusu</h4>
        <p class="text" data-test="live-subject">{{ live.subject }}</p>
        <h4>E-posta metni</h4>
        <p class="text" data-test="live-body">{{ live.body }}</p>
      </template>
    </div>
    <p v-if="content.problem && !campaign.approved" role="alert" data-test="content-problem">{{ content.problem }}</p>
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
      <p v-if="writer" class="note" data-test="content-by">{{ writer }}</p>
    </template>
    <ul v-if="content.warnings.length" class="warning" data-test="warnings">
      <li v-for="warning in content.warnings" :key="warning">{{ warning }}</li>
    </ul>
    <div v-if="askingProduce && !campaign.approved" role="group" aria-label="Yeniden üret" class="warning" data-test="produce-question">
      <p>Elle yazdığınız metin silinecek ve yerine yenisi üretilecek. Devam edilsin mi?</p>
      <button type="button" class="danger" data-test="produce-yes" :disabled="running || sending" @click="confirmProduce">
        Evet, yeniden üret
      </button>
      <button type="button" data-test="produce-no" @click="askingProduce = false">Vazgeç</button>
    </div>
    <p v-else-if="!campaign.approved">
      <button
        v-if="!running && !editing"
        type="button"
        data-test="edit"
        :disabled="sending"
        @click="editing = true"
      >
        {{ written ? 'Metni düzenle' : 'Metni kendim yazayım' }}
      </button>
      <button type="button" :class="{ main: !written }" data-test="produce" :disabled="running || sending || editing" @click="askProduce">
        {{ produceText }}
      </button>
    </p>
  </section>

  <section v-if="preview?.samples?.length && !campaign.approved && !editing" class="card">
    <h3>Alıcılar ne görecek?</h3>
    <p>En uzun mesajları alanlar dahil {{ preview.samples.length }} gerçek alıcı:</p>
    <div v-for="(sample, i) in preview.samples" :key="i" class="sample" data-test="sample">
      <h4>{{ sample.name }}</h4>
      <template v-for="(name, field) in fieldTitles" :key="field">
        <template v-if="sample[field]">
          <p>{{ name }} <small>({{ counted(sample[field], limits[field]) }})</small></p>
          <p class="text">{{ sample[field] }}</p>
        </template>
      </template>
    </div>
  </section>

  <section v-if="preview && !campaign.approved" class="card">
    <div v-if="preview.repeats.length" data-test="repeats" class="warning">
      <p>Onaylanmış benzer kampanyalar var; aynı kişiler mesajı yeniden alabilir:</p>
      <ul>
        <li v-for="repeat in preview.repeats" :key="repeat.id">
          Kampanya {{ repeat.id }}, {{ time(repeat.approved_at) }} ({{
            [repeat.same_brief && 'aynı brief', repeat.same_rule && 'aynı segment']
              .filter(Boolean)
              .join(', ')
          }})
        </li>
      </ul>
      <label>
        <input v-model="confirmed" type="checkbox" data-test="confirm-repeats" />
        Yine de onaylamak istiyorum
      </label>
    </div>
    <DifferenceList
      v-if="campaign.differences?.length"
      :differences="campaign.differences"
      data-test="approval-differences"
    />
    <p v-if="closed" class="warning" data-test="approval-closed">{{ closed }}</p>
    <p>
      <button
        type="button"
        class="main"
        data-test="approve"
        :disabled="running || sending || editing || closed !== '' || unconfirmed"
        @click="emit('approve')"
      >
        {{ approveText }}
      </button>
    </p>
  </section>
</template>

<style scoped>
label {
  display: inline-block;
  margin-right: 1rem;
  padding: 0.25rem 0;
}
.live {
  padding-left: 1rem;
  border-left: 3px solid var(--accent);
}
</style>
