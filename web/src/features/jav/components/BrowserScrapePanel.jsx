import { useEffect, useRef, useState } from 'react'
import { zh } from '@/utils/i18n'

const CODE_PATTERN = /^[A-Z0-9_-]+$/
const JAVBUS_ORIGIN = 'https://www.javbus.com'
const JAVLIBRARY_ORIGIN = 'https://www.javlibrary.com'
const JAVDB_ORIGIN = 'https://javdb.com'
const AVSOX_ORIGIN = 'https://avsox.shop'
const BROWSER_SCRAPE_PROVIDERS = {
  javbus: { name: 'JavBus' },
  javlibrary: { name: 'JavLibrary' },
  javdb: { name: 'JavDB' },
  avsox: { name: 'AVSOX' },
}
const JAVBOSS_EXTENSION_ID = 'iikdjhkpjihfkehccfmkpkdmenmbaacn'
const JAVBOSS_EXTENSION_ORIGIN = `chrome-extension://${JAVBOSS_EXTENSION_ID}`
const JAVBOSS_EXTENSION_BRIDGE_URL = `${JAVBOSS_EXTENSION_ORIGIN}/bridge.html`
const SCRAPE_MESSAGE_CONNECT = 'JAVBOSS_EXTENSION_CONNECT'
const SCRAPE_MESSAGE_READY = 'JAVBOSS_EXTENSION_READY'
const SCRAPE_MESSAGE_METADATA = 'JAVBOSS_SCRAPE_METADATA'
const SCRAPE_MESSAGE_OPEN = 'JAVBOSS_SCRAPE_OPEN'
const SCRAPE_MESSAGE_OPEN_STATUS = 'JAVBOSS_SCRAPE_OPEN_STATUS'

function browserScrapeURL(provider, code) {
  const normalizedCode = String(code || '')
    .trim()
    .toUpperCase()
  const validCode = normalizedCode && CODE_PATTERN.test(normalizedCode)
  if (provider === 'javlibrary') {
    if (!validCode) return `${JAVLIBRARY_ORIGIN}/tw/`
    const url = new URL('/tw/vl_searchbyid.php', JAVLIBRARY_ORIGIN)
    url.searchParams.set('keyword', normalizedCode)
    return url.href
  }
  if (provider === 'javdb') {
    if (!validCode) return `${JAVDB_ORIGIN}/`
    const url = new URL('/search', JAVDB_ORIGIN)
    url.searchParams.set('q', normalizedCode)
    url.searchParams.set('f', 'all')
    return url.href
  }
  if (provider === 'avsox') {
    return validCode
      ? `${AVSOX_ORIGIN}/tw/search/${encodeURIComponent(normalizedCode)}`
      : `${AVSOX_ORIGIN}/tw`
  }
  return validCode ? `${JAVBUS_ORIGIN}/${encodeURIComponent(normalizedCode)}` : JAVBUS_ORIGIN
}

function newBrowserScrapeSessionId() {
  if (typeof crypto?.randomUUID === 'function') return crypto.randomUUID()
  return `javboss-${Date.now()}-${Math.random().toString(36).slice(2)}`
}

function limitedText(value, maxLength) {
  return String(value || '')
    .trim()
    .slice(0, maxLength)
}

function limitedTextList(value, maxItems = 200) {
  if (!Array.isArray(value)) return []
  return value
    .slice(0, maxItems)
    .map((item) => limitedText(item?.name || item, 200))
    .filter(Boolean)
}

function safeExternalURL(value) {
  const candidate = limitedText(value, 2048)
  if (!candidate) return ''
  try {
    const parsed = new URL(candidate)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:' ? parsed.href : ''
  } catch {
    return ''
  }
}

function infoFromBrowserExtension(data, fallbackCode = '') {
  if (!data || typeof data !== 'object') return null
  const code = limitedText(data.code || fallbackCode, 64).toUpperCase()
  if (!code || !CODE_PATTERN.test(code)) return null

  const rawDuration = Number.parseInt(data.duration_min, 10)
  const releaseDate = limitedText(data.release_date, 10)
  return {
    code,
    title: limitedText(data.title, 5000),
    studio: limitedText(data.studio, 500),
    series: limitedText(data.series, 500),
    release_date: /^\d{4}-\d{2}-\d{2}$/.test(releaseDate) ? releaseDate : '',
    duration_min:
      Number.isFinite(rawDuration) && rawDuration >= 0 && rawDuration <= 10000
        ? String(rawDuration)
        : '',
    tags: limitedTextList(data.tags),
    actors: limitedTextList(data.actors, 100),
    cover_url: safeExternalURL(data.cover_url),
    is_uncensored: typeof data.is_uncensored === 'boolean' ? String(data.is_uncensored) : '',
  }
}

export default function BrowserScrapePanel({ code, disabled, onFill, editing = false }) {
  const bridgeRef = useRef(null)
  const providerRef = useRef('')
  const [sessionId] = useState(newBrowserScrapeSessionId)
  const [ready, setReady] = useState(false)
  const [opening, setOpening] = useState(false)
  const [status, setStatus] = useState('')
  const [sourceURL, setSourceURL] = useState('')
  const [pending, setPending] = useState(null)

  useEffect(() => {
    const receiveBrowserScrapeMessage = (event) => {
      if (
        event.origin !== JAVBOSS_EXTENSION_ORIGIN ||
        event.source !== bridgeRef.current?.contentWindow
      ) {
        return
      }
      const message = event.data
      if (!message || message.version !== 1 || message.sessionId !== sessionId) return

      if (message.type === SCRAPE_MESSAGE_READY) {
        setReady(true)
        if (!ready) setStatus(zh('JavBoss 助手已连接', 'JavBoss Assistant connected'))
        return
      }
      if (message.type === SCRAPE_MESSAGE_OPEN_STATUS) {
        setOpening(false)
        setStatus(
          message.ok
            ? zh(
                `已打开 ${providerRef.current || '元数据网站'} 新标签页。`,
                `Opened a new ${providerRef.current || 'metadata site'} tab.`
              )
            : zh(
                `打开新标签页失败：${limitedText(message.error, 300)}`,
                `Failed to open a new tab: ${limitedText(message.error, 300)}`
              )
        )
        return
      }
      if (message.type !== SCRAPE_MESSAGE_METADATA) return

      const nextInfo = infoFromBrowserExtension(message.payload, code)
      if (!nextInfo) {
        setStatus(
          zh('扩展返回的数据无效，请确认当前是作品详情页。', 'The extension returned invalid data.')
        )
        return
      }
      const sourceName = limitedText(message.payload?.source_name, 50) || providerRef.current
      setOpening(false)
      setSourceURL(safeExternalURL(message.payload?.source_url))
      const mismatched = editing && nextInfo.code !== code.toUpperCase()
      if (disabled || mismatched) {
        setPending(nextInfo)
        setStatus(
          mismatched
            ? zh(
                `来源番号 ${nextInfo.code} 与当前番号 ${code} 不同。回填将保留当前番号。`,
                `Source code ${nextInfo.code} differs from ${code}. Filling keeps the current code.`
              )
            : zh('表单正忙，完成后可点击回填。', 'The form is busy. Apply the metadata when ready.')
        )
        return
      }
      setPending(null)
      onFill(nextInfo)
      setStatus(
        zh(
          `已从 ${sourceName} 回填 ${nextInfo.code}，请检查后保存。`,
          `Filled ${nextInfo.code} from ${sourceName}. Review it before saving.`
        )
      )
    }

    window.addEventListener('message', receiveBrowserScrapeMessage)
    return () => window.removeEventListener('message', receiveBrowserScrapeMessage)
  }, [sessionId, code, disabled, editing, onFill, ready])

  useEffect(() => {
    const connect = () => {
      bridgeRef.current?.contentWindow?.postMessage(
        { type: SCRAPE_MESSAGE_CONNECT, sessionId },
        JAVBOSS_EXTENSION_ORIGIN
      )
    }
    const timers = [0, 300, 1000].map((delay) => window.setTimeout(connect, delay))
    return () => timers.forEach((timer) => window.clearTimeout(timer))
  }, [sessionId])

  useEffect(() => {
    if (ready || editing) return undefined
    const timer = window.setTimeout(() => {
      setStatus(
        zh(
          '尚未检测到扩展。请重新加载 browser-extension 目录并刷新 JavBoss。',
          'Extension not detected. Reload the browser-extension directory, then reload JavBoss.'
        )
      )
    }, 5000)
    return () => window.clearTimeout(timer)
  }, [ready, editing])

  useEffect(() => {
    if (!opening) return undefined
    const timer = window.setTimeout(() => {
      setOpening(false)
      setStatus(
        zh(
          '打开元数据网站超时，请重新加载扩展后重试。',
          'Opening the metadata site timed out. Reload the extension and try again.'
        )
      )
    }, 10000)
    return () => window.clearTimeout(timer)
  }, [opening])

  const openBrowserScrapeProvider = (provider) => {
    if (opening) return
    const providerConfig = BROWSER_SCRAPE_PROVIDERS[provider]
    if (!providerConfig) return
    if (!sessionId || !ready) {
      setStatus(
        zh(
          '未连接到扩展，请确认已重新加载扩展并刷新 JavBoss。',
          'Extension is not connected. Reload the extension and the JavBoss page.'
        )
      )
      return
    }
    setPending(null)
    setSourceURL('')
    setOpening(true)
    providerRef.current = providerConfig.name
    setStatus(
      zh(`正在打开 ${providerConfig.name} 新标签页…`, `Opening a new ${providerConfig.name} tab...`)
    )
    bridgeRef.current?.contentWindow?.postMessage(
      {
        type: SCRAPE_MESSAGE_OPEN,
        sessionId,
        url: browserScrapeURL(provider, code),
      },
      JAVBOSS_EXTENSION_ORIGIN
    )
  }

  return (
    <>
      <iframe
        ref={bridgeRef}
        src={JAVBOSS_EXTENSION_BRIDGE_URL}
        title={zh('JavBoss 扩展通信桥', 'JavBoss extension bridge')}
        className="hidden"
        tabIndex={-1}
        aria-hidden="true"
        onLoad={() => {
          if (!sessionId) return
          bridgeRef.current?.contentWindow?.postMessage(
            { type: SCRAPE_MESSAGE_CONNECT, sessionId },
            JAVBOSS_EXTENSION_ORIGIN
          )
        }}
      />
      {(!editing || ready) && (
        <div className="mt-3 rounded border border-dashed border-blue-200 bg-blue-50/60 p-3 dark:border-ui-border dark:bg-ui-surface">
          <div className="text-xs font-medium text-gray-700 dark:text-ui-secondary">
            {zh('使用 JavBoss 助手快速填写', 'Quick fill with JavBoss Assistant')}
          </div>
          <div className="mt-1 text-[11px] leading-4 text-gray-500 dark:text-ui-faint">
            {ready
              ? zh(
                  '点击下方链接跳转到对应网站，在作品详情页右下角点击“回填到 JavBoss”，即可自动提取页面信息并回填。',
                  'Follow a link below to open the site. On the movie details page, click “回填到 JavBoss” in the bottom-right corner to automatically fill in the form with information from the page.'
                )
              : zh(
                  '安装并启用“JavBoss 助手”扩展后即可从网站回填。',
                  'Install and enable JavBoss Assistant to import metadata.'
                )}
          </div>
          <div className="mt-2 flex flex-wrap gap-2">
            {Object.entries(BROWSER_SCRAPE_PROVIDERS).map(([provider, providerConfig]) => (
              <button
                key={provider}
                type="button"
                onClick={() => openBrowserScrapeProvider(provider)}
                disabled={disabled || opening}
                className="rounded border border-blue-300 bg-white px-3 py-1 text-xs font-medium text-ui-primary-hover hover:border-blue-500 hover:bg-blue-50 disabled:opacity-50 dark:border-ui-border dark:bg-ui-surface dark:text-blue-300 dark:hover:border-blue-500 dark:hover:bg-ui-blue-hover"
              >
                {opening && providerRef.current === providerConfig.name
                  ? zh('正在打开…', 'Opening...')
                  : zh(`打开 ${providerConfig.name}`, `Open ${providerConfig.name}`)}
              </button>
            ))}
          </div>
          {status ? (
            <div
              role="status"
              className={`mt-2 text-xs leading-5 ${
                ready
                  ? 'text-ui-primary-hover dark:text-blue-300'
                  : 'text-amber-700 dark:text-amber-300'
              }`}
            >
              {status}
            </div>
          ) : null}
          {pending && (
            <div className="mt-2 flex gap-3 text-xs">
              <button
                type="button"
                disabled={disabled}
                className="rounded bg-ui-primary px-3 py-1 text-white disabled:opacity-50"
                onClick={() => {
                  onFill(pending)
                  setPending(null)
                  setStatus(
                    zh('已回填，请检查后保存。', 'Metadata applied. Review it before saving.')
                  )
                }}
              >
                {zh('确认回填', 'Apply metadata')}
              </button>
              <button
                type="button"
                onClick={() => {
                  setPending(null)
                  setSourceURL('')
                  setStatus(zh('已忽略本次回填。', 'Metadata discarded.'))
                }}
              >
                {zh('忽略', 'Discard')}
              </button>
            </div>
          )}
          {sourceURL ? (
            <div
              className="mt-1 truncate text-xs text-gray-400 dark:text-ui-faint"
              title={sourceURL}
            >
              {sourceURL}
            </div>
          ) : null}
        </div>
      )}
    </>
  )
}
