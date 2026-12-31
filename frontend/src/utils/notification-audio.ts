// Keep one unlocked context, but never leave an idle output running in WebKit.
export function notificationAudio(create = () => new (window.AudioContext || (window as any).webkitAudioContext)() as AudioContext) {
  let context: AudioContext | undefined
  let pending = false, disposed = false, active = 0
  let tail = Promise.resolve()
  const cleanups = new Set<() => void>()

  function close() {
    const old = context
    context = undefined
    for (const stop of [...cleanups]) stop()
    if (old) void old.close().catch(() => {})
  }

  function serialize(ctx: AudioContext, work: () => Promise<void>) {
    tail = tail.then(async () => {
      if (ctx !== context || disposed) return
      let timer: ReturnType<typeof setTimeout> | undefined
      try {
        await Promise.race([work(), new Promise<void>((_, reject) => { timer = setTimeout(reject, 2000) })])
      } catch {
        if (ctx === context) close()
      } finally { clearTimeout(timer) }
    })
  }
  function idle(ctx: AudioContext) {
    serialize(ctx, async () => {
      if (!active && ctx.state !== 'suspended') await ctx.suspend()
    })
  }
  function play() {
    if (disposed) return
    if (!context) { pending = true; return }
    const ctx = context
    serialize(ctx, async () => {
      if (ctx.state !== 'running') await ctx.resume()
      if (ctx !== context || disposed) return
      const now = ctx.currentTime
      const master = ctx.createGain()
      master.gain.setValueAtTime(.72, now)
      master.connect(ctx.destination)
      const sources: [OscillatorNode, GainNode][] = []
      let remaining = 2
      active++
      const finish = () => {
        if (!cleanups.delete(finish)) return
        clearTimeout(timer)
        for (const [osc, gain] of sources) {
          osc.onended = null
          osc.disconnect()
          gain.disconnect()
        }
        master.disconnect()
        if (--active === 0 && ctx === context) idle(ctx)
      }
      const timer = setTimeout(finish, 1200)
      cleanups.add(finish)
      for (const [frequency, start, duration] of [[880, 0, .18], [1175, .11, .21]]) {
        const osc = ctx.createOscillator()
        const gain = ctx.createGain()
        sources.push([osc, gain])
        osc.frequency.value = frequency
        gain.gain.setValueAtTime(.0001, now + start)
        gain.gain.exponentialRampToValueAtTime(.18, now + start + .012)
        gain.gain.exponentialRampToValueAtTime(.0001, now + start + duration)
        osc.connect(gain).connect(master)
        osc.onended = () => { if (--remaining === 0) finish() }
        osc.start(now + start)
        osc.stop(now + start + duration + .01)
      }
    })
  }
  function unlock() {
    if (context || disposed) return
    try {
      const ctx = context = create()
      // Resume synchronously inside the user gesture, before any await.
      const ready = ctx.resume()
      serialize(ctx, () => ready)
      if (pending) { pending = false; play() }
      else idle(ctx)
    } catch { close() }
  }
  return { unlock, play, clearPending() { pending = false }, dispose() { disposed = true; close() } }
}
