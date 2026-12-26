<script setup lang="ts">
import { RouterView } from 'vue-router'
</script>

<template>
  <main>
    <h1>Smart Campaign Composer</h1>
    <!-- A page per address: the router would keep the page of one campaign for another. -->
    <RouterView :key="$route.path" />
  </main>
</template>

<style>
body {
  margin: 2rem auto;
  max-width: 40rem;
  padding: 0 1rem;
  font-family: system-ui, sans-serif;
}
</style>
