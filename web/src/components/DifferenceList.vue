<script setup lang="ts">
// What the server found in the brief or in the conditions alone.
defineProps<{ differences: string[] }>()
</script>

<template>
  <div class="warning">
    <p>Koşullar brief'ten farklı olabilir:</p>
    <ul>
      <li v-for="difference in differences" :key="difference">{{ difference }}</li>
    </ul>
  </div>
</template>

<style scoped>
.warning {
  border: 2px solid #b45309;
  background: #fef3c7;
  padding: 0.75rem;
}
</style>
