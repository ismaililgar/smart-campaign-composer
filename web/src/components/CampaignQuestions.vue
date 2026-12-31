<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Answer, Answered, Questions } from '../api'

// One instance serves one round: the parent keys it by the round.
const props = defineProps<{ questions: Questions; answered?: Answered[]; sending: boolean }>()
const emit = defineEmits<{ answer: [round: number, answers: Answer[]] }>()

// The number of the chosen option, from 1, or the marketer's own text.
const chosen = ref<(number | 'typed' | undefined)[]>([])
const typed = ref<string[]>([])

// Characters as the server counts them; length counts an emoji twice.
const maxTyped = 500
const lengthOf = (i: number) => Array.from(typed.value[i] ?? '').length

const visible = /[^\s\p{C}\p{Z}\p{Default_Ignorable_Code_Point}]/u
const complete = computed(() =>
  props.questions.items.every((_, i) =>
    chosen.value[i] === 'typed'
      ? visible.test(typed.value[i] ?? '') && lengthOf(i) <= maxTyped
      : chosen.value[i] !== undefined,
  ),
)

function submit() {
  if (!complete.value || props.sending) return
  const answers = props.questions.items.map((_, i): Answer => {
    const choice = chosen.value[i]!
    return choice === 'typed' ? { text: typed.value[i]! } : { option: choice }
  })
  emit('answer', props.questions.round, answers)
}
</script>

<template>
  <form data-test="questions" @submit.prevent="submit">
    <h3>Sorular</h3>
    <p class="note">Şifre, anahtar ya da kart numarası gerekmez; yazmayın.</p>
    <p class="note">Seçenekleri LLM önerdi.</p>
    <fieldset v-for="(question, i) in questions.items" :key="i" data-test="question">
      <legend>{{ question.text }}</legend>
      <p v-if="answered?.some((a) => a.question === question.text)">Önceki cevabınız anlaşılamadı.</p>
      <label v-for="(option, j) in question.options" :key="j">
        <input v-model="chosen[i]" type="radio" :name="`question-${i}`" :value="j + 1" />
        {{ option }}
      </label>
      <label>
        <input v-model="chosen[i]" type="radio" :name="`question-${i}`" value="typed" />
        Başka bir cevap
      </label>
      <textarea
        v-model="typed[i]"
        data-test="typed"
        aria-label="Başka bir cevap"
        rows="2"
        @input="chosen[i] = 'typed'"
      ></textarea>
      <p v-if="typed[i]" class="note" data-test="count">
        {{ lengthOf(i) }} / {{ maxTyped }} karakter<template v-if="lengthOf(i) > maxTyped"
          >. {{ lengthOf(i) - maxTyped }} karakter silin.</template
        >
      </p>
    </fieldset>
    <button type="submit" class="main" data-test="answer" :disabled="sending || !complete">Cevapla</button>
  </form>
</template>

<style scoped>
legend,
label {
  overflow-wrap: anywhere;
}
label {
  display: block;
  padding: 0.25rem 0;
}
</style>
