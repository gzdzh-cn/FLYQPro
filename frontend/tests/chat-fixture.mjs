// The test mounts the real chat and viewer pages with isolated Wails services.
export const Events = { On(name, fn) { window.listeners[name] = fn; return () => {} } }
export const System = { IsMac: () => true, IsWindows: () => false }
export const Window = { SetTitle: async () => {}, SetBackgroundColour: async () => {} }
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
  NetworkStatus: {}, EnsureConversation: 'conv-peer', ListMessages: messages,
  GetAttachmentThumbnail: png, GetUpdateSettings: { auto: false }
}
export const ChatService = new Proxy({}, {
  get(_, name) {
    return async (...args) => {
      if (['OpenImageViewer', 'WriteText', 'CopyImage'].includes(name)) {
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
