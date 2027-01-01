<script setup lang="ts">
import type { ChannelCounts, Recipients } from '../api'

defineProps<{ recipients: Recipients }>()

const number = (n: number) => n.toLocaleString('tr-TR')
const columns = (c: ChannelCounts) => [c.sms, c.email, c.total]
</script>

<template>
  <p v-if="recipients.everyone" class="warning" role="alert">
    <strong>Dikkat: bu segment izni olan herkesi kapsıyor.</strong>
  </p>
  <table>
    <tbody>
      <tr>
        <th></th>
        <th>SMS</th>
        <th>E-posta</th>
        <th>Farklı kişi</th>
      </tr>
      <tr>
        <th>Seçilen kişi</th>
        <td v-for="(n, i) in columns(recipients.selected)" :key="i">{{ number(n) }}</td>
      </tr>
      <tr>
        <th>Ulaşılabilir kişi</th>
        <td v-for="(n, i) in columns(recipients.reachable)" :key="i">{{ number(n) }}</td>
      </tr>
    </tbody>
  </table>
  <p class="note">İki kanaldan da mesaj alacak kişi bir kez sayılır.</p>
  <p v-if="recipients.selected.total === 0" class="warning">
    Bu segmente uyan 0 kişi var. Brief'i değiştirip yeni bir kampanya oluşturun.
  </p>
</template>

<style scoped>
td,
th {
  padding-right: 1.25rem;
}
td:last-child,
th:last-child {
  padding-right: 0.4rem;
}
</style>
