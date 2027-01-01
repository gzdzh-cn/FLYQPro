<template>
  <section class="shortcut-panel">
    <header>
      <div><h3>快捷键</h3><p>仅在飞秋窗口处于前台时生效。编辑文字时保留光标移动快捷键。</p></div>
      <label><IconSearch /><input type="search" v-model="query" placeholder="搜索快捷键或功能" aria-label="搜索快捷键或功能" /></label>
    </header>
    <div class="shortcut-grid">
      <section v-for="[group, rows] in results" :key="group" class="shortcut-card">
        <h4>{{ group }}</h4>
        <div v-for="row in rows" :key="row.label" class="shortcut-row">
          <span>{{ row.label }}</span>
          <span class="bindings">
            <template v-for="(keys, i) in row.bindings" :key="i">
              <small v-if="i">或</small>
              <kbd v-for="key in keys" :key="key" :title="key">{{ keyLabel(key) }}</kbd>
            </template>
          </span>
        </div>
      </section>
    </div>
    <p v-if="!results.size" role="status">未找到匹配的快捷键，请尝试其他功能名称或按键。</p>
  </section>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { IconSearch } from '@arco-design/web-vue/es/icon'
import { shortcuts, keyLabel } from '@/utils/shortcuts'

const query = ref('')
const normalize = (s: string) => s.toLowerCase().replace(/command|⌘/g, 'cmd').replace(/control|⌃/g, 'ctrl')
  .replace(/⇧/g, 'shift').replace(/[\s+]/g, '')
const rows = Object.values(shortcuts)
const results = computed(() => {
  const groups = new Map<string, typeof rows>()
  const term = query.value.trim()
  for (const row of rows) {
    const fields = [row.label, row.group, ...row.bindings.flatMap(keys => [keys.join(''), keys.map(keyLabel).join('')])]
    if (term && !fields.some(s => normalize(term) ? normalize(s).includes(normalize(term)) : s.includes(term))) continue
    if (!groups.has(row.group)) groups.set(row.group, [])
    groups.get(row.group)!.push(row)
  }
  return groups
})
</script>

<style scoped>
.shortcut-panel { color:var(--text); min-width:0; }
header, label, .shortcut-row, .bindings { display:flex; align-items:center; gap:8px }
header, .shortcut-row { justify-content:space-between }
header { flex-wrap:wrap; margin-bottom:20px; gap:16px }
h3 { font-size:20px; margin:0 0 6px }
p, small { color:var(--muted); margin:0; font-size:13px; line-height:1.6 }
label { color:var(--muted); border:1px solid var(--line); background:var(--surface-1); border-radius:10px; padding:9px 12px }
label:focus-within { border-color:var(--accent) }
input { border:0; outline:none; color:var(--text); background:transparent; font:inherit; width:186px }
.shortcut-grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(345px,100%),1fr)); gap:16px; align-items:start }
.shortcut-card { background:var(--surface-1); border:1px solid var(--line); border-radius:14px; padding:0 18px 6px }
h4 { margin:0; padding:16px 0; font-size:15px }
.shortcut-row { min-height:43px; border-top:1px solid var(--line); padding:7px 0; font-size:13px }
.bindings { gap:5px; flex-shrink:0 }
kbd { display:inline-grid; place-items:center; box-sizing:border-box; min-width:26px; height:25px; padding:0 6px; font:500 13px system-ui; background:var(--surface-2); border:1px solid var(--line); border-bottom-width:2px; border-radius:6px }
</style>
