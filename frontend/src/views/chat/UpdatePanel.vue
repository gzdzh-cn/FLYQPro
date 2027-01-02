<template>
  <Teleport v-if="showControls" defer to="#flyq-update-controls">
  <div class="update-controls">
    <label>每天自动检查更新 <a-switch :model-value="auto" @change="setAuto" /></label>
    <a-button :loading="checking" @click="check(true)">检查更新</a-button>
  </div>
  </Teleport>
  <a-modal v-model:visible="visible" :title="'发现新版本 v' + info.version" :footer="false"
    :mask-closable="false" :closable="!busy" :esc-to-close="!busy" :width="460">
    <div class="update-meta">当前 v{{ current }} · 安装包 {{ size(info.size) }}</div>
    <div class="update-notes">{{ info.notes }}</div>
    <template v-if="downloading">
      <a-progress :percent="Math.min(1, downloaded / info.size)" />
      <div>{{ size(downloaded) }} / {{ size(info.size) }}</div>
    </template>
    <div v-if="installing && !isMac">请确认 Windows 授权提示。安装向导将等待飞秋退出后再替换程序。</div>
    <div v-else-if="ready">已验证更新签名和安装包。安装时将退出飞秋，请先保存未发送的内容。</div>
    <div v-if="warning" class="update-warning" role="alert">{{ warning }}</div>
    <div class="update-actions">
      <a-button v-if="downloading" @click="cancel">取消下载</a-button>
      <template v-else>
        <a-button v-if="!ready" type="text" @click="skip">跳过此版本</a-button>
        <a-button :disabled="installing" @click="visible = false">稍后提醒</a-button>
        <a-button v-if="ready" type="primary" :loading="installing" @click="install">
          {{ isMac ? '安装并重启' : '启动安装向导' }}
        </a-button>
        <a-button v-else type="primary" @click="download">立即更新</a-button>
      </template>
    </div>
  </a-modal>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Message } from '@arco-design/web-vue'
import { Events } from '@wailsio/runtime'
import { UpdateService } from '/#/flyqpro/internal/service'

const props = defineProps<{ current: string; isMac: boolean; showControls: boolean }>()
const info = ref({version:'', notes:'', size:0})
const auto = ref(true)
const visible = ref(false)
const checking = ref(false)
const downloading = ref(false)
const installing = ref(false)
const ready = ref(false)
const busy = computed(() => downloading.value || installing.value)
const downloaded = ref(0)
const warning = ref('')
const size = (n: number) => (n / 1048576).toFixed(1) + ' MiB'
const explain = (e: unknown) => e instanceof Error ? e.message : String(e)
let cancelled = false
let stop: (() => void) | undefined
let timer = 0
let interval = 0
async function setAuto(value: unknown) {
  try {
    await UpdateService.SaveUpdateSettings(Boolean(value))
    auto.value = Boolean(value)
  } catch (e) { Message.error(explain(e)) }
}
async function check(manual: boolean) {
  if (busy.value || checking.value || visible.value || (!manual && !auto.value)) return
  checking.value = true
  try {
    const result = await UpdateService.CheckForUpdates(manual)
    if (!result.available) {
      if (manual) Message.success('当前已是最新版本')
      return
    }
    info.value = result
    ready.value = false
    warning.value = ''
    visible.value = true
  } catch (e) { if (manual) Message.error(explain(e)) }
  finally { checking.value = false }
}
async function skip() {
  try { await UpdateService.SkipUpdate(); visible.value = false }
  catch (e) { warning.value = explain(e) }
}
async function download() {
  if (busy.value) return
  cancelled = false
  warning.value = ''
  downloading.value = true
  downloaded.value = 0
  try {
    await UpdateService.DownloadUpdate()
    ready.value = !cancelled
  } catch (e) { if (!cancelled) warning.value = explain(e) }
  finally { downloading.value = false }
}
async function cancel() {
  cancelled = true
  try { await UpdateService.CancelUpdate() } catch (e) { warning.value = explain(e) }
}
async function install() {
  if (busy.value) return
  installing.value = true
  warning.value = ''
  try {
    await UpdateService.InstallUpdate()
    // Windows queues shutdown. Keep the button locked until the app exits.
    if (props.isMac) installing.value = false
  } catch (e) {
    installing.value = false
    warning.value = explain(e)
  }
}
onMounted(() => {
  if (!/Mac|Win/i.test(navigator.platform)) return
  stop = Events.On('update:progress', (ev: any) => { downloaded.value = Number(ev.data) || 0 })
  void UpdateService.GetUpdateSettings().then(p => { auto.value = p.auto }).catch(() => {})
  timer = window.setTimeout(() => check(false), 15000)
  interval = window.setInterval(() => check(false), 3600000)
})
onBeforeUnmount(() => { stop?.(); window.clearTimeout(timer); window.clearInterval(interval) })
</script>

<style scoped>
.update-controls,.update-controls label,.update-actions { display:flex; align-items:center; gap:12px }
.update-controls { justify-content:space-between; max-width:380px; margin: 14px auto; font-size:14px }
.update-actions { justify-content:flex-end; margin-top:20px }
.update-meta { color:var(--color-text-3) }
.update-notes { margin:16px 0; max-height:34vh; overflow:auto; white-space:pre-wrap; line-height:1.7; overflow-wrap:anywhere }
.update-warning { color:rgb(var(--danger-6)); margin-top:10px; overflow-wrap:anywhere }
</style>
