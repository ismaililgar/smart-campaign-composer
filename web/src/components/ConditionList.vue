<script setup lang="ts">
import type { Condition } from '../api'

// A group lists its children, which may be groups again.
defineProps<{ condition: Condition }>()
</script>

<template>
  <li>
    {{ condition.text }}
    <ul v-if="condition.children?.length">
      <ConditionList v-for="(child, i) in condition.children" :key="i" :condition="child" />
    </ul>
  </li>
</template>
