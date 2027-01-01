import { onBeforeUnmount, onMounted } from 'vue'
import { Events, System, Window } from '@wailsio/runtime'

export const mac = (() => {
  try { return System.IsMac() } catch { return /Mac/i.test(navigator.platform) }
})()

// Each binding is a list of alternatives. The last token is the key.
const mod = mac ? 'Cmd' : 'Ctrl'
const groups = ['窗口与导航', '聊天操作', '图片查看器', '共享盘']
function item(group: number, label: string, ...bindings: string[]) {
  return { group: groups[group], label, bindings: bindings.map(b => b.replace('Mod', mod).split(' ')) }
}
export const shortcuts = {
  settings: item(0, '打开设置', 'Mod ,'),
  minimize: item(0, '最小化当前窗口', 'Mod M'),
  close: item(0, '关闭当前窗口', 'Mod W'),
  maximize: item(0, '最大化或还原', 'Mod Shift M'),
  fullscreen: item(0, '全屏或退出全屏', mac ? 'Ctrl Cmd F' : 'F11'),
  friends: item(0, '好友', 'Mod 1'),
  discover: item(0, '发现', 'Mod 2'),
  favorites: item(0, '收藏', 'Mod 3'),
  shared: item(0, '共享', 'Mod 4'),
  help: item(0, '快捷键速查表', 'Mod /'),
  find: item(1, '搜索好友', 'Mod F'),
  focus: item(1, '聚焦消息输入框', 'Mod L'),
  prevChat: item(1, '上一个会话', 'Mod ArrowUp'),
  nextChat: item(1, '下一个会话', 'Mod ArrowDown'),
  latest: item(1, '跳到最新消息', 'Mod J'),
  file: item(1, '选择发送文件', 'Mod O'),
  emoji: item(1, '表情面板', 'Mod E'),
  info: item(1, '好友资料', 'Mod I'),
  friendDrive: item(1, '打开好友共享盘', 'Mod Shift O'),
  send: item(1, '发送消息', 'Enter'),
  newline: item(1, '消息换行', 'Shift Enter'),
  copy: item(1, '复制选中或多选的文字', 'Mod C'),
  paste: item(1, '粘贴文字或图片', 'Mod V'),
  escape: item(1, '取消当前操作', 'Escape'),
  previous: item(2, '上一张', 'ArrowLeft'),
  next: item(2, '下一张', 'ArrowRight'),
  zoomIn: item(2, '放大', '+', '='),
  zoomOut: item(2, '缩小', '-'),
  reset: item(2, '恢复初始显示', '0'),
  rotate: item(2, '向左旋转 90°', 'R'),
  copyImage: item(2, '复制当前图片', 'Mod C'),
  exitViewer: item(2, '关闭查看器', 'Escape', 'Space'),
  searchFiles: item(3, '搜索文件', 'Mod F'),
  refresh: item(3, '刷新目录', 'Mod R'),
  parent: item(3, '返回上级目录', mac ? 'Cmd ArrowUp' : 'Alt ArrowUp'),
  openEntry: item(3, '打开选中项目', 'Enter'),
  closeMenu: item(3, '关闭搜索或菜单', 'Escape'),
}
export type Shortcut = keyof typeof shortcuts
export type Actions = Partial<Record<Shortcut, (event: KeyboardEvent) => unknown>>
const symbols: Record<string, string> = {
  Cmd: '⌘', Ctrl: mac ? '⌃' : 'Ctrl', Shift: mac ? '⇧' : 'Shift',
  ArrowUp: '↑', ArrowDown: '↓', ArrowLeft: '←', ArrowRight: '→', Escape: 'Esc', Space: '空格',
}
export const keyLabel = (key: string) => symbols[key] || key
export function hint(id: Shortcut, label = shortcuts[id].label) {
  return label + '  ' + shortcuts[id].bindings.map(b => b.map(keyLabel).join(mac ? ' ' : ' + ')).join(' / ')
}
export function editing(target: EventTarget | null) {
  return target instanceof HTMLElement && (target.isContentEditable || !!target.closest('input,textarea,select,[role="textbox"]'))
}
export function modalOpen() {
  return Array.from(document.querySelectorAll('.arco-modal-wrapper, .arco-drawer, [role="dialog"], .arco-select-dropdown'))
    .some(el => el.getClientRects().length > 0)
}
export function composing(e: KeyboardEvent) {
  return e.isComposing || e.keyCode === 229 || e.key === 'Process'
}
export function matches(e: KeyboardEvent, id: Shortcut) {
  if (composing(e)) return false
  const key = e.key === ' ' ? 'Space' : e.key.length === 1 ? e.key.toUpperCase() : e.key
  return shortcuts[id].bindings.some(keys => {
    const last = keys[keys.length - 1]
    if (keys.includes('Cmd') !== e.metaKey || keys.includes('Ctrl') !== e.ctrlKey || keys.includes('Alt') !== e.altKey) return false
    if (last === '+') return key === '+'
    if (keys.includes('Shift') !== e.shiftKey) return false
    // Chinese input sources may report full-width punctuation.
    return last === key || (last === ',' && e.code === 'Comma') || (last === '/' && e.code === 'Slash')
  })
}

export function useShortcuts(actions: Actions, enabled = () => true) {
  const ids = Object.keys(actions) as Shortcut[]
  function handle(e: KeyboardEvent) {
    if (e.defaultPrevented || composing(e) || !enabled()) return
    const id = ids.find(id => matches(e, id))
    if (!id || modalOpen()) return
    // Keep native key repeat for editing and navigating text fields.
    if (editing(e.target) && ['prevChat', 'nextChat', 'parent', 'copy', 'openEntry'].includes(id)) return
    if (e.repeat && id !== 'zoomIn' && id !== 'zoomOut') { e.preventDefault(); return }
    if (actions[id]?.(e) !== false) e.preventDefault()
  }
  onMounted(() => window.addEventListener('keydown', handle))
  onBeforeUnmount(() => window.removeEventListener('keydown', handle))
}

// Native Edit > Copy can dispatch a copy event without keydown on macOS.
export function useCopy(action: () => boolean) {
  function copy(e: Event) {
    if (!e.defaultPrevented && !editing(e.target) && window.getSelection()?.isCollapsed !== false && !modalOpen() && action()) {
      e.preventDefault()
    }
  }
  onMounted(() => document.addEventListener('copy', copy))
  onBeforeUnmount(() => document.removeEventListener('copy', copy))
  return (e: KeyboardEvent) => {
    if (editing(e.target) || window.getSelection()?.isCollapsed === false) return false
    return action()
  }
}

export function windowActions(close: () => void): Actions {
  return {
    close, minimize: () => Window.Minimise(), maximize: () => Window.ToggleMaximise(),
    fullscreen: () => Window.ToggleFullscreen(),
    settings: () => Events.Emit('flyq:settings', 'general'),
    help: () => Events.Emit('flyq:settings', 'shortcuts'),
  }
}
