<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Compartment, EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { StreamLanguage } from '@codemirror/language'
import { properties } from '@codemirror/legacy-modes/mode/properties'
import { oneDark } from '@codemirror/theme-one-dark'
import { basicSetup } from 'codemirror'

const props = defineProps<{
  modelValue: string
  dark?: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', val: string): void
}>()

const containerRef = ref<HTMLElement | null>(null)
let view: EditorView | null = null
const themeCompartment = new Compartment()

function buildThemeExtension(isDark: boolean) {
  if (isDark) {
    return [
      oneDark,
      EditorView.theme(
        {
          '&': {
            backgroundColor: 'var(--dm-terminal-bg)',
            color: 'var(--dm-terminal-text)',
          },
          '.cm-gutters': {
            backgroundColor: 'var(--dm-elevated-bg)',
            color: 'var(--dm-text-muted)',
            borderRight: '1px solid var(--dm-border)',
          },
        },
        { dark: true }
      ),
    ]
  }
  return EditorView.theme({
    '&': {
      backgroundColor: 'var(--dm-terminal-bg)',
      color: 'var(--dm-terminal-text)',
    },
    '.cm-gutters': {
      backgroundColor: 'var(--dm-elevated-bg)',
      color: 'var(--dm-text-muted)',
      borderRight: '1px solid var(--dm-border)',
    },
  })
}

onMounted(() => {
  if (!containerRef.value) return

  const state = EditorState.create({
    doc: props.modelValue ?? '',
    extensions: [
      basicSetup,
      StreamLanguage.define(properties),
      themeCompartment.of(buildThemeExtension(Boolean(props.dark))),
      EditorView.theme({
        '&': {
          height: '440px',
          fontSize: '13px',
          borderRadius: 'var(--dm-radius-card)',
          border: '1px solid var(--dm-border)',
          overflow: 'hidden',
        },
        '.cm-scroller': {
          overflow: 'auto',
          fontFamily: "'JetBrains Mono', 'Cascadia Mono', Consolas, monospace",
        },
      }),
      EditorView.updateListener.of((update) => {
        if (update.docChanged) {
          emit('update:modelValue', update.state.doc.toString())
        }
      }),
    ],
  })

  view = new EditorView({
    state,
    parent: containerRef.value,
  })
})

watch(
  () => props.modelValue,
  (nextVal) => {
    if (!view) return
    const current = view.state.doc.toString()
    if (nextVal !== current) {
      view.dispatch({
        changes: { from: 0, to: current.length, insert: nextVal ?? '' },
      })
    }
  }
)

watch(
  () => props.dark,
  (isDark) => {
    if (!view) return
    view.dispatch({
      effects: themeCompartment.reconfigure(buildThemeExtension(Boolean(isDark))),
    })
  }
)

onBeforeUnmount(() => {
  view?.destroy()
  view = null
})
</script>

<template>
  <div ref="containerRef" />
</template>
