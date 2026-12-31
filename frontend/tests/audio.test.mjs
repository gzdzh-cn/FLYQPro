import { test } from 'node:test'
import assert from 'node:assert/strict'
import { notificationAudio } from '../src/utils/notification-audio.ts'
const flush = () => new Promise(resolve => setImmediate(resolve))
test('idle, overlapping tones, pause and teardown', async () => {
  const sources = []
  function node() {
    return { gain: {setValueAtTime(){}, exponentialRampToValueAtTime(){}}, frequency:{},
      connect(dest){return dest}, disconnect(){this.off=true}, start(){}, stop(){} }
  }
  const ctx = {state:'suspended',createGain:node,createOscillator(){const n=node();sources.push(n);return n},
    async resume(){this.state='running'}, async suspend(){this.state='suspended'},async close(){this.state='closed'}}
  const tone = notificationAudio(()=>ctx)
  tone.unlock()
  await flush()
  assert.equal(ctx.state,'suspended')
  tone.play();tone.play()
  await flush()
  assert.equal(sources.length,4)
  for(const n of sources.slice(0,3)) n.onended()
  await flush()
  assert.equal(ctx.state,'running')
  sources[3].onended()
  await flush()
  assert.ok(sources.every(n=>n.off))
  assert.equal(ctx.state,'suspended')
  tone.play();tone.dispose()
  await flush()
  assert.equal(ctx.state,'closed')
  assert.equal(sources.length,4)
})
