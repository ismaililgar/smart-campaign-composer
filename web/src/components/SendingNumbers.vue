<script setup lang="ts">
import { computed } from 'vue'
import type { ByChannel, Channels } from '../api'

// Where the messages of an approved campaign stand on each channel.
const props = defineProps<{ numbers: ByChannel; channels: Channels; completed: boolean }>()

const count = (n: number) => n.toLocaleString('tr-TR')

const rows = computed(() =>
  (['sms', 'email'] as const)
    .filter((name) => props.channels[name])
    .map((name) => {
      const n = props.numbers[name]
      const waiting = n.queued + n.sending
      return {
        name,
        title: { sms: 'SMS', email: 'E-posta' }[name],
        cells: {
          // First, so that a narrow screen shows it without scrolling.
          ...(!props.completed && { speed: `${count(n.per_second)} / sn` }),
          sent: count(n.sent),
          waiting: count(waiting),
          failed: count(n.failed),
          uncertain: count(n.uncertain),
          skipped: count(n.skipped),
          cancelled: count(n.cancelled),
          total: count(waiting + n.sent + n.failed + n.uncertain + n.skipped + n.cancelled),
        },
      }
    }),
)
const any = (state: 'failed' | 'uncertain') => rows.value.some(({ name }) => props.numbers[name][state] > 0)
</script>

<template>
  <div class="wide">
    <table>
      <thead>
        <tr>
          <th scope="col">Kanal</th>
          <th v-if="!completed" scope="col">Hız</th>
          <th scope="col">Gönderildi</th>
          <th scope="col">Bekliyor</th>
          <th scope="col">Gönderilemedi</th>
          <th scope="col">Belirsiz</th>
          <th scope="col">İzin yok</th>
          <th scope="col">İptal</th>
          <th scope="col">Toplam</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.name" :data-test="`numbers-${row.name}`">
          <th scope="row">{{ row.title }}</th>
          <td v-for="(text, name) in row.cells" :key="name" :data-of="name">{{ text }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <p v-if="!completed">
    <small>
      Hız, son 5 saniyenin ortalamasıdır. Kampanyalar onay sırasıyla gönderilir; hız 0 ise önce başka bir
      kampanya gönderiliyor olabilir.
    </small>
  </p>
  <p v-if="any('failed')" data-test="means-failed">
    <strong>Gönderilemedi:</strong> Sağlayıcı mesajı reddetti ya da bir saat içinde kabul etmedi.
  </p>
  <p v-if="any('uncertain')" data-test="means-uncertain">
    <strong>Belirsiz:</strong> Mesaj sağlayıcıya iletilmiş olabilir ama yanıt alınamadı; ulaşıp ulaşmadığı
    bilinmiyor. Kişi aynı mesajı iki kez almasın diye bir daha gönderilmez.
  </p>
</template>

<style scoped>
.wide {
  overflow-x: auto;
}
table {
  border-collapse: collapse;
  font-size: 0.875rem;
}
th,
td {
  padding: 0.25rem 0.4rem;
  text-align: right;
  white-space: nowrap;
}
th:first-child {
  text-align: left;
}
</style>
