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
