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
    <tr>
      <th></th>
      <th>SMS</th>
      <th>E-posta</th>
      <th>Toplam</th>
    </tr>
    <tr>
      <th>Seçilen kişi</th>
      <td v-for="(n, i) in columns(recipients.selected)" :key="i">{{ number(n) }}</td>
    </tr>
    <tr>
      <th>Ulaşılabilir kişi</th>
      <td v-for="(n, i) in columns(recipients.reachable)" :key="i">{{ number(n) }}</td>
    </tr>
  </table>
  <p v-if="recipients.selected.total === 0" class="warning">
    Bu segmente uyan 0 kişi var. Brief'i değiştirip yeni bir kampanya oluşturun.
  </p>
</template>

<style scoped>
.warning {
  border: 2px solid #b45309;
  background: #fef3c7;
  padding: 0.75rem;
}
td,
th {
  padding: 0.25rem 0.75rem;
  text-align: left;
}
</style>
