<script setup lang="ts">
import { ref } from 'vue'
import { fetchPeopleCount } from '../api'

type State = { status: 'loading' } | { status: 'ready'; count: number } | { status: 'error' }

const state = ref<State>({ status: 'loading' })

async function load() {
  state.value = { status: 'loading' }
  try {
    state.value = { status: 'ready', count: await fetchPeopleCount() }
  } catch {
    state.value = { status: 'error' }
  }
}

void load()
</script>

<template>
  <p v-if="state.status === 'loading'">Yükleniyor…</p>
  <p v-else-if="state.status === 'ready'" class="note">
    Sistemdeki kişi sayısı: <strong>{{ state.count.toLocaleString('tr-TR') }}</strong>
  </p>
  <div v-else role="alert">
    <p>Kişi sayısı alınamadı.</p>
    <button type="button" @click="load">Tekrar dene</button>
  </div>
</template>
