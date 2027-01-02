// The test mounts the real chat and viewer pages with isolated Wails services.
export const Events = { On(name, fn) { window.listeners[name] = fn; return () => {} } }
export const System = { IsMac: () => !window.windowsMode, IsWindows: () => !!window.windowsMode }
export const Window = { SetTitle: async () => {}, SetBackgroundColour: async () => {} }
for (const method of ['Minimise', 'ToggleMaximise', 'Close', 'ToggleFullscreen', 'UnMinimise', 'Show', 'Focus']) {
  Window[method] = async () => window.actions.push([method])
}
export const Clipboard = {}
export const Browser = {}
window.listeners = {}
window.actions = []
const png = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/aXcAAAAASUVORK5CYII='
const row = i => ({
  messageId: String(i), conversationId: 'conv-peer', senderDeviceId: i % 2 ? 'me' : 'peer',
  kind: 'text', status: 'sent', createdAt: new Date().toISOString(),
  content: i < 48 ? '文字' + i : '中文 🧩\nhttps://example.com/ ' + '长文'.repeat(280)
})
window.pic = i => ({
  ...row(i), kind: 'file', attachmentId: 'img' + i, attachmentMime: 'image/png',
  attachmentName: i + '.png', attachmentPath: i + '.png', attachmentStatus: i % 2 ? 'sent' : 'saved'
})
const messages = [...Array.from({ length: 50 }, (_, i) => row(i)), window.pic(50), window.pic(51)]
const replies = {
  GetProfile: { nickname: 'me', theme: 'system' }, GetDeviceInfo: { deviceId: 'me' },
  ListPeers: [{ nickname: 'friend', deviceId: 'peer', relation: 'friend', online: true }],
  ListConversations: [], ListFriendRequests: [], ListActiveTransfers: [], ListRecoveryTasks: [],
  PickFiles: ['/demo/first.txt'],
  GetSharedFoldersStatus: { enabled: true, folders: [{id:'folder',name:'工作资料'}] },
  NetworkStatus: {}, EnsureConversation: 'conv-peer', ListMessages: messages,
  GetAttachmentThumbnail: png, GetUpdateSettings: { auto: false }
}
export const ChatService = new Proxy({}, {
  get(_, name) {
    return async (...args) => {
      if (name === 'CheckForUpdates') return { available: true, version: '1.0.0', size: 1024, notes: '更新测试' }
      if (name === 'InstallUpdate') {
        window.actions.push([name])
        if (window.cancelElevation) throw new Error('已取消授权')
        return
      }
      if (name === 'ListPeers' && window.twoPeers) return [...replies.ListPeers, {nickname:'second',deviceId:'other',relation:'friend',online:true}]
      if (name === 'EnsureConversation') return 'conv-' + args[0]
      if (name === 'ListMessages' && args[0] === 'conv-other') return []
      if (name === 'ListSharedEntriesPage') {
        window.lastFolder = args[1]
        window.folderLoads = (window.folderLoads || 0) + 1
        return { entries: args[1] ? [] : [{name:'文档',relativePath:'dir',entryId:'dir',isDirectory:true},{name:'image.png',relativePath:'image.png',entryId:'file'}] }
      }
      if (name === 'SendMessageWithMetadata') {
        window.actions.push([name, ...args])
        return { ...row(100), content:args[1] }
      }
      if (['OpenSharedPreviewFast', 'CopySharedImage', 'OpenImageViewer', 'WriteText', 'CopyImage'].includes(name)) {
        if (window.failCopy) throw new Error('本地附件不存在')
        window.actions.push([name, ...args])
      }
      if (name === 'GetMessage') return messages.find(m => m.messageId === args[0])
      if (name === 'CreateAttachmentPreviewURL') {
        if (args[0] === 'img51') throw new Error('本地附件不存在')
        return png
      }
      return replies[name] ?? ''
    }
  }
})
export {
  ChatService as UpdateService, ChatService as ClipboardService, ChatService as AppBadgeService,
  ChatService as ImageViewerService, ChatService as SharedDriveWindowService, ChatService as PreviewStreamService
}
