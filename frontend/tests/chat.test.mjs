import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import vue from '@vitejs/plugin-vue'
import { chromium } from 'playwright'

const relative = path => fileURLToPath(new URL(path, import.meta.url))
const fixture = relative('./chat-fixture.mjs')

test('chat actions, pointer capture, bottom follow and missing originals', async t => {
  const server = await createServer({
    root: relative('../'), configFile: false, plugins: [vue()],
    resolve: { alias: { '@wailsio/runtime': fixture, '/#/flyqpro/internal/service': fixture, '@': relative('../src') } },
    css: { preprocessorOptions: { less: { javascriptEnabled: true } } },
    server: { host: '127.0.0.1', port: 5184, hmr: false }
  })
  t.after(() => server.close())
  await server.listen()
  const browser = await chromium.launch({ channel: process.env.CHAT_BROWSER || 'chrome' })
  t.after(() => browser.close())
  const page = await browser.newPage({ viewport: { width: 1120, height: 900 }, colorScheme: 'light' })
  page.setDefaultTimeout(10000)
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  const url = server.resolvedUrls.local[0]
  await page.goto(url)
  const row = id => page.locator('[data-message-id="' + id + '"]')
  const image = id => row(id).locator('.image-message img')
  const actions = () => page.evaluate(() => window.actions.splice(0))
  const gap = async label => {
    await page.waitForTimeout(400)
    const delta = await page.locator('.message-scroll').evaluate(el => el.scrollHeight - el.clientHeight - el.scrollTop)
    assert.ok(Math.abs(delta) <= 2, label + ': ' + delta + 'px')
    t.diagnostic(label + ': ' + delta + 'px')
  }
  await image(51).waitFor()
  await gap('initial')
  for (const id of [50, 51]) {
    const buttons = row(id).locator('.attachment-complete-actions button')
    assert.deepEqual(await buttons.allTextContents(), ['复制', '打开', '打开文件夹', '详情'])
    for (const click of [() => image(id).click(), () => image(id).dblclick(), () => buttons.nth(1).click(),
      () => row(id).locator('.image-message').press('Enter')]) {
      await click()
      assert.deepEqual(await actions(), [['OpenImageViewer', 'conv-peer', String(id)]])
    }
    await buttons.first().click()
    assert.deepEqual(await actions(), [['CopyImage', 'img' + id]])
  }
  const a = await image(51).boundingBox()
  const b = await image(50).boundingBox()
  await page.mouse.move(a.x + 30, a.y + 12)
  await page.mouse.down()
  await page.mouse.move(a.x + 46, a.y + 12)
  assert.equal(await page.locator('.message-select-toggle').count(), 0)
  await page.mouse.move(b.x + 30, b.y + b.height - 15, { steps: 12 })
  await page.mouse.up()
  const checked = page.locator('.message-select-toggle.checked')
  assert.equal(await checked.count(), 2)
  await image(51).click()
  assert.equal(await checked.count(), 1)
  assert.deepEqual(await actions(), [])
  await page.locator('.selection-cancel').click()
  for (const id of [46, 47, 48, 49]) {
    const text = id < 48 ? '文字' + id : '中文 🧩\nhttps://example.com/ ' + '长文'.repeat(280)
    await row(id).locator('.message-copy').click()
    assert.deepEqual(await actions(), [['WriteText', text]])
  }
  await image(51).click({ button: 'right' })
  await page.locator('.message-context-menu').getByText('复制', { exact: true }).click()
  assert.deepEqual(await actions(), [['CopyImage', 'img51']])
  await page.locator('.message-scroll').evaluate(el => { el.scrollTop = el.scrollHeight })
  await gap('back to bottom')
  for (const id of [52, 53]) {
    await page.evaluate(id => window.listeners['chat:message']({ data: {
      ...window.pic(id), attachmentPath: '', attachmentStatus: id === 52 ? 'receiving' : 'sending'
    } }), id)
    await gap('image ' + id)
    assert.equal(await row(id).locator('.attachment-complete-actions').count(), 0)
    await page.evaluate(id => window.listeners['transfer-progress']({ data: {
      attachmentId: 'img' + id, phase: 'completed', direction: id === 52 ? 'receive' : 'send',
      fileSize: 99, transferred: 99, percent: 100
    } }), id)
    // The final path may arrive after the progress bar already reports completion.
    await page.evaluate(id => window.listeners['chat:attachment']({ data: {
      ...(id === 53 ? { conversationId: 'conv-peer' } : {}),
      attachmentId: 'img' + id, messageId: String(id), status: id === 52 ? 'saved' : 'sent', localPath: id + '.png'
    } }), id)
    await gap('completed ' + id)
    assert.equal(await row(id).locator('.attachment-complete-actions').count(), 1)
    await row(id).getByRole('button', { name: '复制', exact: true }).click()
    assert.deepEqual(await actions(), [['CopyImage', 'img' + id]])
  }
  await page.locator('.composer textarea').evaluate(el => {
    const data = new DataTransfer()
    const bytes = atob(document.querySelector('.image-message img').src.split(',')[1])
    data.items.add(new File([Uint8Array.from(bytes, c => c.charCodeAt(0))], 'copy.png', { type: 'image/png' }))
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  })
  await page.locator('.pending-image img').waitFor()
  await gap('pasted preview')
  await page.setViewportSize({ width: 930, height: 560 })
  await gap('resized')
  await page.evaluate(() => { window.failCopy = true })
  await row(53).getByRole('button', { name: '复制', exact: true }).click()
  await page.getByText('本地附件不存在', { exact: true }).waitFor()
  assert.deepEqual(await actions(), [])
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.reload()
  await page.locator('.chat-app.theme-dark').waitFor()
  await image(51).waitFor()
  await gap('dark theme')
  await page.goto(url + '#/image-viewer?conversationId=conv-peer&messageId=51')
  await page.getByText('本地原图文件不存在，当前显示缩略图').waitFor()
  await page.locator('.image-nav-side-prev button').click()
  await page.locator('.preview-original.preview-image-visible').waitFor()
  assert.deepEqual(errors, [])
})
