import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { chromePath, startChrome } from './chrome.js'

const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

export const browserUnavailable = !existsSync(chromePath) || typeof WebSocket === 'undefined'

async function startFixtureServer(cacheDir, plugins = []) {
  const { createServer } = await import('vite')
  const root = fileURLToPath(new URL('../../', import.meta.url))
  const server = await createServer({
    root,
    cacheDir,
    plugins: [
      ...plugins,
      {
        name: 'browser-fixture-images',
        configureServer(server) {
          const prefixes = Object.keys(server.config.server.proxy || {})
          server.middlewares.use((request, response, next) => {
            // <img> bypasses the fixtures' window.fetch mocks. Explicit fixture
            // middleware runs first; otherwise model a missing backend image.
            const path = new URL(request.url, 'http://localhost').pathname
            if (
              request.headers['sec-fetch-dest'] !== 'image' ||
              !prefixes.some((prefix) => path === prefix || path.startsWith(`${prefix}/`))
            )
              return next()
            response.writeHead(404, { 'Cache-Control': 'no-store' })
            response.end()
          })
        },
      },
    ],
    server: { port: 0, host: '127.0.0.1' },
  })
  await server.listen()
  const origin = `http://127.0.0.1:${server.httpServer.address().port}`
  return { origin, close: () => server.close() }
}

// Node's test runner owns the shard server. Each test file runs in a child process.
let sharedServer

export async function globalSetup() {
  sharedServer = await startFixtureServer('node_modules/.vite-browser-shard')
  process.env.JAVBOSS_TEST_ORIGIN = sharedServer.origin
}

export async function globalTeardown() {
  await sharedServer.close()
}

export async function openBrowser(
  t,
  { cacheDir = 'node_modules/.vite-app-test', plugins = [], chromeArgs = [] } = {}
) {
  let origin = process.env.JAVBOSS_TEST_ORIGIN
  // Custom transforms and middleware belong to the individual test.
  if (!origin || plugins.length) {
    const server = await startFixtureServer(cacheDir, plugins)
    t.after(server.close)
    origin = server.origin
  }
  const { port } = await startChrome(t, { args: chromeArgs })
  const target = await (
    await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })
  ).json()
  const socket = new WebSocket(target.webSocketDebuggerUrl)
  await new Promise((resolve) => socket.addEventListener('open', resolve, { once: true }))
  t.after(() => socket.close())
  let sequence = 0
  const pending = new Map()
  socket.addEventListener('message', ({ data }) => {
    const message = JSON.parse(data)
    if (pending.has(message.id)) {
      pending.get(message.id)(message)
      pending.delete(message.id)
    }
  })
  const command = (method, params = {}) =>
    new Promise((resolve) => {
      const id = ++sequence
      pending.set(id, resolve)
      socket.send(JSON.stringify({ id, method, params }))
    })
  // Fixtures assert English UI text. Pin the browser language instead of
  // inheriting the developer's OS language (Chrome on macOS ignores --lang).
  const { result: browserVersion } = await command('Browser.getVersion')
  await command('Emulation.setUserAgentOverride', {
    userAgent: browserVersion.userAgent,
    acceptLanguage: 'en-US,en',
  })
  const evaluate = async (expression) => {
    const reply = await command('Runtime.evaluate', {
      expression,
      returnByValue: true,
      awaitPromise: true,
    })
    assert.ok(!reply.error && !reply.result?.exceptionDetails, JSON.stringify(reply))
    return reply.result.result.value
  }
  // The first page can be waiting for Vite's cold dependency build on a busy runner.
  // Keep the shorter polling budget for interactions once the fixture is ready.
  let firstWait = true
  const waitFor = async (expression) => {
    const attempts = firstWait ? 300 : 100
    firstWait = false
    for (let i = 0; i < attempts; i++) {
      if (await evaluate(`Boolean(${expression})`)) {
        await pause(100)
        return
      }
      await pause(50)
    }
    assert.fail(`Timed out: ${expression}; URL: ${await evaluate('location.href')}`)
  }
  const reloadPage = async () => {
    const previousTimeOrigin = await evaluate('performance.timeOrigin')
    await command('Page.reload')
    // The CDP reply can arrive while the previous document is still visible.
    await waitFor(`performance.timeOrigin !== ${previousTimeOrigin}`)
  }
  return { origin, command, evaluate, waitFor, reloadPage }
}
