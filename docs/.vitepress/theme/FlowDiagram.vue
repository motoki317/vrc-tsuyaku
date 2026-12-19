<script setup lang="ts">
defineProps<{
  pc: string
  microphone: string
  audio: string
  browser: string
  chatbox: string
  downloads: string
  updates: string
  internet: string
}>()
</script>

<template>
  <svg viewBox="0 0 440 410" role="img" fill="currentColor" text-anchor="middle" font-size="16">
    <defs>
      <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto">
        <path d="M0 0L10 5L0 10Z" />
      </marker>
    </defs>
    <rect x="1" y="1" width="438" height="301" rx="14" fill="none" stroke="currentColor" />
    <text x="220" y="27" font-weight="bold">{{ pc }}</text>
    <g v-for="(source, i) in [microphone, audio]" :key="source" :transform="`translate(${110 + i * 220})`">
      <text y="59">{{ source }}</text>
      <rect x="-94" y="94" width="188" height="38" rx="8" opacity="0.1" />
      <text y="119" font-weight="bold">VRC Tsuyaku</text>
      <text y="183">{{ browser }}</text>
      <text y="333">{{ i ? updates : downloads }}</text>
      <g stroke="currentColor" stroke-width="2" marker-end="url(#arrow)">
        <path d="M0 68v21" />
        <path d="M0 136v22" />
        <path d="M0 302v10" />
        <path d="M0 339v28" />
      </g>
    </g>
    <path d="M58 132v88h52v36" fill="none" stroke="currentColor" stroke-width="2" marker-end="url(#arrow)" />
    <text x="166" y="214">OSC · 127.0.0.1:9000</text>
    <text x="110" y="281">{{ chatbox }}</text>
    <rect x="1" y="371" width="438" height="38" rx="10" fill="none" stroke="currentColor" />
    <text x="220" y="396" font-weight="bold">{{ internet }}</text>
  </svg>
</template>
