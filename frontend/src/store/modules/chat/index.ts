import { defineStore } from 'pinia'
import type { AttachmentMigrationProgress, Conversation, FriendRequest, Message, NetworkStatus, Peer, Profile, TransferProgress, TransferProgressByDirection, TransferSnapshot } from './types'

const requestInProgress = new Set(['queued', 'sent', 'pending'])
const terminalTransferPhases = new Set(['completed', 'canceled', 'cancelled', 'rejected', 'failed'])
const terminalAttachmentStatuses = new Set([...terminalTransferPhases, 'sent', 'saved'])
const persistenceTransferPhases = new Set(['writing', 'durability_sync', 'checkpoint_persist', 'ack_emit'])
const lifecycleTransferPhases = new Set(['queued', 'resuming', 'retrying', 'waiting_network', 'paused', 'paused_local', 'paused_peer', 'paused_network_unstable', 'completed', 'canceled', 'cancelled', 'rejected', 'failed'])

function isTerminalTransfer(progress?: TransferProgress) {
  return Boolean(progress && (terminalTransferPhases.has(progress.phase) || ['completed', 'cancelled', 'failed'].includes(progress.state || '')))
}

function transferGeneration(progress?: TransferProgress) {
  return progress?.generation === undefined ? 0 : Number(progress.generation)
}

function metricGeneration(progress?: TransferProgress) {
  return progress?.metricGeneration === undefined ? 0 : Number(progress.metricGeneration)
}

function progressIsOlder(progress: TransferProgress, previous?: TransferProgress) {
  if (!previous) return false
  if (progress.metricGeneration !== undefined && previous.metricGeneration !== undefined) {
    const generation = metricGeneration(progress)
    const previousGeneration = metricGeneration(previous)
    if (generation !== previousGeneration) return generation < previousGeneration
  }
  if (progress.generation !== undefined && previous.generation !== undefined) {
    const generation = transferGeneration(progress)
    const previousGeneration = transferGeneration(previous)
    if (generation !== previousGeneration) return generation < previousGeneration
  }
  // The initial send/queued event can arrive after the receiver has already
  // accepted the offer. It belongs to the same logical transfer and must not
  // move the sender back to the queue after data or a pause has been observed.
  if (progress.direction === 'send' && progress.phase === 'queued' && previous.direction === 'send') {
    const sameMetricGeneration = progress.metricGeneration === undefined || previous.metricGeneration === undefined ||
      metricGeneration(progress) === metricGeneration(previous)
    const receiverStarted = ['transferring', 'receiving', 'remote-receive', 'writing', 'durability_sync', 'checkpoint_persist', 'ack_emit', 'paused', 'paused_local', 'paused_peer', 'paused_network_unstable', 'resuming', 'retrying', 'waiting_network', 'completed', 'failed', 'canceled', 'cancelled', 'rejected'].includes(previous.phase) ||
      Number(previous.metricSeq ?? 0) > 0 || Number(previous.checkpointSeq ?? 0) > 0 || Number(previous.durableBytes ?? previous.transferred ?? 0) > 0
    if (sameMetricGeneration && receiverStarted) return true
  }
  // A backend heartbeat deliberately reuses the last durable metric sequence
  // and byte count. It is still newer when it carries a newer elapsed clock or
  // phase, and must not be discarded by the durable-counter ordering below.
  if (progress.elapsedHeartbeat && previous.elapsedHeartbeat !== false) {
    const sameMetric = metricGeneration(progress) === metricGeneration(previous) &&
      Number(progress.generation ?? 0) === Number(previous.generation ?? 0) &&
      Number(progress.metricSeq ?? 0) === Number(previous.metricSeq ?? 0) &&
      Number(progress.durableBytes ?? progress.transferred ?? 0) === Number(previous.durableBytes ?? previous.transferred ?? 0)
    if (sameMetric && Number(progress.elapsedMs ?? -1) >= Number(previous.elapsedMs ?? -1)) return false
  }
  const orderedFields: Array<keyof TransferProgress> = ['checkpointSeq', 'durableBytes', 'metricSeq']
  let comparable = false
  let strictlyOlder = false
  for (const field of orderedFields) {
    const currentValue = progress[field]
    const previousValue = previous[field]
    if (currentValue === undefined || previousValue === undefined) continue
    const currentNumber = Number(currentValue)
    const previousNumber = Number(previousValue)
    if (Number.isFinite(currentNumber) && Number.isFinite(previousNumber) && currentNumber !== previousNumber) {
      comparable = true
      if (currentNumber > previousNumber) return false
      strictlyOlder = true
    }
  }
  // A phase-only event can arrive after a metric snapshot through the Wails
  // event queue. It must not erase the snapshot's speed/bytes just because it
  // has no metric sequence of its own.
  if (previous.metricSeq !== undefined && progress.metricSeq === undefined) {
    const currentDurable = Number(progress.durableBytes ?? progress.transferred ?? 0)
    const previousDurable = Number(previous.durableBytes ?? previous.transferred ?? 0)
    const currentCheckpoint = Number(progress.checkpointSeq ?? 0)
    const previousCheckpoint = Number(previous.checkpointSeq ?? 0)
    if (currentDurable <= previousDurable && currentCheckpoint <= previousCheckpoint) return true
  }
  if (progress.metricSeq !== undefined && previous.metricSeq !== undefined &&
      Number(progress.metricSeq) === Number(previous.metricSeq) &&
      persistenceTransferPhases.has(progress.phase) && ['transferring', 'receiving'].includes(previous.phase)) {
    return true
  }
  // Backend goroutines can stamp events before delivery, so updatedAt is only
  // a fallback after the monotonic transfer counters have been compared.
  const updatedAt = Date.parse(progress.updatedAt || '')
  const previousUpdatedAt = Date.parse(previous.updatedAt || '')
  if (Number.isFinite(updatedAt) && Number.isFinite(previousUpdatedAt) && updatedAt < previousUpdatedAt) return true
  // Lifecycle events are valid without throughput counters. They must be able
  // to move the state while retaining the latest metric fields.
  if (lifecycleTransferPhases.has(progress.phase)) return false
  return comparable && strictlyOlder
}

function mergeMonotonicProgress(previous: TransferProgress | undefined, incoming: TransferProgress): TransferProgress {
  const next = { ...(previous || {}), ...incoming } as TransferProgress
  const sameMetricGeneration = !previous || previous.metricGeneration === undefined || incoming.metricGeneration === undefined || metricGeneration(previous) === metricGeneration(incoming)
  if (sameMetricGeneration && previous?.elapsedMs !== undefined && (next.elapsedMs === undefined || Number(next.elapsedMs) < Number(previous.elapsedMs))) {
    next.elapsedMs = previous.elapsedMs
  }
  if (sameMetricGeneration && previous?.effectiveTransferMs !== undefined && (next.effectiveTransferMs === undefined || Number(next.effectiveTransferMs) < Number(previous.effectiveTransferMs))) {
    next.effectiveTransferMs = previous.effectiveTransferMs
  }
  if (sameMetricGeneration && previous?.metricStartedBytes !== undefined && next.metricStartedBytes === undefined) {
    next.metricStartedBytes = previous.metricStartedBytes
  }
  if (sameMetricGeneration && previous?.metricLastBytes !== undefined && (next.metricLastBytes === undefined || Number(next.metricLastBytes) < Number(previous.metricLastBytes))) {
    next.metricLastBytes = previous.metricLastBytes
  }
  const cumulativeDiagnostics: Array<keyof TransferProgress> = [
    'receiverWriteMs', 'durabilitySyncMs', 'resumePersistMs', 'ackWaitMs',
    'finalHashMs', 'destinationCommitMs', 'metadataCommitMs', 'dataTransferMs',
    'finalizationMs', 'totalDurationMs', 'reconnectCount', 'retransmittedBytes',
  ]
  if (sameMetricGeneration && previous) {
    cumulativeDiagnostics.forEach((field) => {
      const oldValue = Number(previous[field] ?? 0)
      const newValue = Number(next[field] ?? 0)
      if (oldValue > newValue) (next as any)[field] = oldValue
    })
  }
  return next
}

function requestTime(request: FriendRequest) {
  const updated = Date.parse(request.updatedAt || '')
  const created = Date.parse(request.createdAt || '')
  return Number.isFinite(updated) ? updated : Number.isFinite(created) ? created : 0
}

function requestStatusRank(status: string) {
  switch (status) {
    case 'accepted': return 5
    case 'rejected': return 4
    case 'failed': return 3
    case 'superseded': return 2
    default: return 1
  }
}

const discoveryNameCollator = new Intl.Collator('zh-Hans-u-co-pinyin', { sensitivity: 'base', numeric: true })

function peerDisplayName(peer: Peer) {
  return (peer.remark || peer.nickname || '').trim()
}

/** Keep history in state, but expose one current request projection per device. */
function latestRequestsByDevice(requests: FriendRequest[]) {
  const grouped = new Map<string, FriendRequest[]>()
  requests.forEach((request) => {
    const key = request.deviceId || request.requestId
    const list = grouped.get(key) || []
    list.push(request)
    grouped.set(key, list)
  })
  return [...grouped.values()]
    .map((list) => {
      const active = list.filter((request) => requestInProgress.has(request.status))
      const incoming = active.filter((request) => request.direction !== 'sent')
      const outgoing = active.filter((request) => request.direction === 'sent')
      const mutual = incoming.length > 0 && outgoing.length > 0
      const candidates = mutual ? incoming : active.length ? active : list
      const selected = [...candidates].sort((left, right) => {
        const timeDelta = requestTime(right) - requestTime(left)
        return timeDelta || requestStatusRank(right.status) - requestStatusRank(left.status) || right.requestId.localeCompare(left.requestId)
      })[0]
      return selected && mutual ? { ...selected, direction: 'mutual' } : selected
    })
    .filter(Boolean) as FriendRequest[]
}

export const useChatStore = defineStore('chat', {
  state: () => ({
    profile: { nickname: '新用户', avatarPath: '', discoverable: false, autoSave: false, fileSavePath: '', theme: 'system', launchAtStartup: false, sharedRootPath: '', sharedEnabled: false, sharedDriveMultiWindow: false, showHiddenFiles: false, directoryOpenMode: 'double' } as Profile,
    deviceId: '',
    peers: [] as Peer[],
    // A hide action is local UI state as well as a persisted peer flag.  Keep
    // it separately so an already queued peer-updated event cannot resurrect
    // the row with an older visibleInFriends=true snapshot.
    hiddenFriendIds: {} as Record<string, boolean>,
    conversations: [] as Conversation[],
    requests: [] as FriendRequest[],
    messages: {} as Record<string, Message[]>,
    network: { status: 'unknown', interfaces: [], localIps: [], discoveryPort: 39190, chatPort: 0, peerCount: 0, onlineCount: 0, lastScanAt: '' } as NetworkStatus,
    activeSection: 'friends',
    activePeerId: '',
    lastMessageEvent: null as Message | null,
    transferProgress: {} as Record<string, TransferProgress>,
    transferHistory: {} as Record<string, TransferProgress>,
    transferProgressByDirection: {} as Record<string, TransferProgressByDirection>,
    transferHistoryByDirection: {} as Record<string, TransferProgressByDirection>,
    attachmentMigration: { active: false, phase: '', sourceRoot: '', targetRoot: '', current: 0, total: 0, fileName: '', peerDeviceId: '', migrated: 0, skipped: 0, failed: 0, unclassified: 0, errorMessage: '' } as AttachmentMigrationProgress & { active: boolean },
  }),
  getters: {
    // A removal tombstone is retained for identity/synchronization, but it is
    // not a contact. It must stay discoverable as a stranger so the user can
    // send a fresh request, and must never reappear in 通讯录 after a page
    // reload merely because the peer was rediscovered.
    contacts: (state) => state.peers.filter((peer) => peer.relation === 'friend' && peer.friendshipState !== 'removed'),
    friends: (state) => state.peers.filter((peer) => !state.hiddenFriendIds[peer.deviceId] && peer.visibleInFriends !== false && (peer.relation === 'friend' || peer.friendshipState === 'removed')),
    discovered: (state) => state.peers
      .filter((peer) => peer.discoveryVisible && peer.online)
      .sort((left, right) => discoveryNameCollator.compare(peerDisplayName(left), peerDisplayName(right)) || left.deviceId.localeCompare(right.deviceId)),
    visibleRequests: (state) => latestRequestsByDevice(state.requests),
    pendingRequests: (state) => latestRequestsByDevice(state.requests).filter((request) => request.status === 'pending' && request.direction !== 'sent' && !state.peers.some((peer) => peer.deviceId === request.deviceId && peer.relation === 'friend' && peer.friendshipState !== 'removed')),
    activePeer: (state) => state.peers.find((peer) => peer.deviceId === state.activePeerId),
  },
  actions: {
    handleEvent(name: string, value: any) {
      if (name === 'chat:profile-updated') this.profile = { ...this.profile, ...value }
      if (name === 'chat:network-status') this.network = value
      if (name === 'chat:peer-updated') {
        this.peers = (value || []).map((peer: Peer) => this.hiddenFriendIds[peer.deviceId] && peer.relation === 'friend'
          ? { ...peer, visibleInFriends: false }
          : peer)
      }
      if (name === 'chat:friend-request' && value?.requestId) {
        // Keep the raw lifecycle by request id. The getter projects it to one
        // row per device, preserving both directions for mutual requests.
        this.requests = [value, ...this.requests.filter((item) => item.requestId !== value.requestId)]
      }
      if (name === 'chat:friend-request-updated') {
        if (value?.status === 'accepted' && value?.deviceId) delete this.hiddenFriendIds[value.deviceId]
        const index = this.requests.findIndex((item) => item.requestId === value?.requestId)
        if (index < 0 && value?.requestId) {
          // Supersede events may arrive before the initial list refresh. Keep
          // them as history; projection hides them when an active row exists.
          this.requests = [value, ...this.requests]
        }
        else if (index >= 0) this.requests[index] = { ...this.requests[index], ...value }
      }
      if (name === 'chat:message-status') {
        Object.values(this.messages).forEach((list) => list.forEach((item) => { if (item.messageId === value?.messageId) item.status = value.status }))
        return
      }
      if (name === 'transfer-progress') {
        const progress = value as TransferProgress
        if (progress?.attachmentId) {
          const attachmentId = progress.attachmentId
          const activeDirections = this.transferProgressByDirection[attachmentId] || {}
          let historyDirections = this.transferHistoryByDirection[attachmentId] || {}
          const existingTerminal = this.transferHistory[attachmentId]
          if (existingTerminal && isTerminalTransfer(existingTerminal)) {
            const startsRetry = ['queued', 'retrying', 'resuming'].includes(progress.phase)
            const comparableGeneration = progress.generation !== undefined && existingTerminal.generation !== undefined
            const newerGeneration = comparableGeneration && transferGeneration(progress) > transferGeneration(existingTerminal)
            if (!startsRetry && comparableGeneration && transferGeneration(progress) <= transferGeneration(existingTerminal)) return
            if (startsRetry || newerGeneration) {
              delete this.transferHistory[attachmentId]
              delete this.transferHistoryByDirection[attachmentId]
              historyDirections = {}
            }
          }
          const previous = activeDirections[progress.direction] || historyDirections[progress.direction]
          if (progressIsOlder(progress, previous)) return
          const previousDirection = historyDirections[progress.direction] || activeDirections[progress.direction]
          const directionSnapshot = mergeMonotonicProgress(previousDirection, progress)
          const directions = { ...historyDirections, ...activeDirections, [progress.direction]: directionSnapshot }
          const snapshot = mergeMonotonicProgress({ ...this.transferHistory[attachmentId], ...this.transferProgress[attachmentId] }, progress)
          if (isTerminalTransfer(progress)) {
            this.transferHistory[attachmentId] = snapshot
            this.transferHistoryByDirection[attachmentId] = directions
            delete this.transferProgress[attachmentId]
            delete this.transferProgressByDirection[attachmentId]
            const historyIds = Object.keys(this.transferHistory)
            while (historyIds.length > 100) {
              const oldId = historyIds.shift() as string
              delete this.transferHistory[oldId]
              delete this.transferHistoryByDirection[oldId]
            }
          } else {
            this.transferProgress[attachmentId] = snapshot
            this.transferProgressByDirection[attachmentId] = { ...activeDirections, [progress.direction]: directionSnapshot }
          }
        }
        return
      }
      // A compact attachment event carries localPath/status, even if it also
      // includes a conversation ID. The path can arrive after 100% progress.
      if (name === 'chat:attachment' && value?.attachmentId && value.status && !value.kind) {
        const lists = value.conversationId ? [this.messages[value.conversationId] || []] : Object.values(this.messages)
        const terminal = this.transferHistory[value.attachmentId]
        if (terminal && isTerminalTransfer(terminal) && !terminalAttachmentStatuses.has(value.status)) return
        for (const list of lists) {
          const item = list.find(message => message.attachmentId === value.attachmentId)
          if (!item) continue
          if (value.conversationId) item.status = value.status
          item.attachmentStatus = value.status
          if (value.localPath) item.attachmentPath = value.localPath
        }
        return
      }
      if (name === 'chat:attachment-migration') {
        const progress = value as AttachmentMigrationProgress
        this.attachmentMigration = { ...this.attachmentMigration, ...progress, active: !['completed', 'failed'].includes(progress.phase) }
        if (progress.phase === 'completed') this.attachmentMigration.active = false
        if (progress.phase === 'failed') this.attachmentMigration.active = false
        return
      }
      if (name === 'chat:message' || name === 'chat:attachment') {
        if (!value?.conversationId) return
        const list = this.messages[value.conversationId] || []
        const index = list.findIndex((item) => item.messageId === value.messageId)
        if (index < 0) {
          this.messages[value.conversationId] = [...list, value]
          const peerDeviceId = value.conversationId.startsWith('conv-') ? value.conversationId.slice(5) : ''
          const incoming = value.senderDeviceId !== this.deviceId
          // Only a newly received text message is allowed to restore a
          // hidden friend.  Attachments and status events must not do so.
          if (name === 'chat:message' && incoming && value.kind === 'text') {
            delete this.hiddenFriendIds[peerDeviceId]
            this.peers = this.peers.map((peer) => peer.deviceId === peerDeviceId ? { ...peer, visibleInFriends: true } : peer)
          }
          const conversation = this.conversations.find((item) => item.conversationId === value.conversationId || item.peerDeviceId === peerDeviceId)
          if (conversation) {
            conversation.lastMessage = value.content || value.attachmentName || ''
            conversation.lastMessageAt = value.createdAt || conversation.lastMessageAt
            if (incoming) conversation.unreadCount = (conversation.unreadCount || 0) + 1
          } else if (peerDeviceId) {
            this.conversations = [...this.conversations, {
              conversationId: value.conversationId,
              peerDeviceId,
              lastMessage: value.content || value.attachmentName || '',
              lastMessageAt: value.createdAt || '',
              unreadCount: incoming ? 1 : 0,
              pinned: false,
            }]
          }
          if (name === 'chat:message') this.lastMessageEvent = value
        } else {
          const next = list.slice()
          const previous = next[index]
          const terminal = previous.attachmentId ? this.transferHistory[previous.attachmentId] : undefined
          const incomingStatus = value.attachmentStatus || value.status
          if (terminal && isTerminalTransfer(terminal) && !terminalAttachmentStatuses.has(incomingStatus)) {
            return
          }
          // Completion/status events can arrive after the asynchronous image
          // thumbnail event. Do not let an older payload with an empty preview
          // erase the thumbnail already shown in the conversation.
          next[index] = {
            ...next[index],
            ...value,
            attachmentThumbnail: value.attachmentThumbnail || next[index].attachmentThumbnail,
            attachmentThumbnailMime: value.attachmentThumbnailMime || next[index].attachmentThumbnailMime,
          }
          this.messages[value.conversationId] = next
        }
      }
    },
    hydrateTransferSnapshots(snapshots: TransferSnapshot[]) {
      for (const snapshot of snapshots || []) {
        if (snapshot?.attachmentId && snapshot.direction && snapshot.phase) {
          this.handleEvent('transfer-progress', snapshot)
        }
      }
    },
    selectPeer(deviceId: string) { this.activePeerId = deviceId },
    setDeviceId(deviceId: string) { this.deviceId = deviceId },
    clearConversationUnread(deviceId: string) {
      const conversation = this.conversations.find((item) => item.peerDeviceId === deviceId)
      if (conversation) conversation.unreadCount = 0
    },
    clearConversationLocal(deviceId: string): Message[] {
      const conversationId = `conv-${deviceId}`
      const removed = this.messages[conversationId] || []
      delete this.messages[conversationId]
      this.conversations = this.conversations.filter((item) => item.peerDeviceId !== deviceId)
      return removed
    },
    hideFriendLocally(deviceId: string) { this.hiddenFriendIds[deviceId] = true },
    clearHiddenFriend(deviceId: string) {
      delete this.hiddenFriendIds[deviceId]
      this.peers = this.peers.map((peer) => peer.deviceId === deviceId ? { ...peer, visibleInFriends: true } : peer)
    },
    setSection(section: string) { this.activeSection = section },
  },
})
