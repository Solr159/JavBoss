import { useEffect, useLayoutEffect, useRef } from 'react'
import { zh } from '@/utils/i18n'
import PanelDivider from '@/features/playback/components/PanelDivider'

export default function PlaybackScreenshots({ shots, resize, captureKey, onSeek, onDelete }) {
  const { items, active, loading, error, refresh } = shots
  const selected = useRef(null)
  const timer = useRef(null)
  const columns = resize.width < 208 ? 1 : Math.max(2, Math.floor((resize.width - 24) / 108))
  const follow = () => selected.current?.scrollIntoView({ block: 'nearest' })
  // Let the user browse other rows without playback immediately pulling the grid back.
  const pauseFollow = () => {
    clearTimeout(timer.current)
    timer.current = setTimeout(() => {
      timer.current = null
      follow()
    }, 6000)
  }
  useEffect(() => () => clearTimeout(timer.current), [])
  useLayoutEffect(() => {
    if (!timer.current) follow()
  }, [active, items, resize.width])
  useEffect(() => {
    const resume = () => {
      clearTimeout(timer.current)
      timer.current = null
      follow()
    }
    const player = shots.player
    if (!player || player.isDisposed()) return
    player.on('seeked', resume)
    return () => {
      if (!player.isDisposed()) player.off('seeked', resume)
    }
  }, [shots.player])

  const title = zh('视频截图', 'Video screenshots')
  return (
    <>
      <PanelDivider resize={resize} />
      <aside
        id="browser-screenshots"
        aria-label={title}
        style={{ width: resize.width }}
        className="player-shots flex h-full min-h-0 shrink-0 flex-col overflow-hidden rounded-lg"
      >
        <h3 className="flex h-7 shrink-0 items-center justify-between px-2 text-xs font-medium leading-4">
          {title}
          {resize.width >= 175 && (
            <span className="text-[11px] font-normal tabular-nums leading-4">
              {zh(items.length + ' 张', String(items.length))}
            </span>
          )}
        </h3>
        {items.length ? (
          <div
            className="player-shot-grid"
            style={{ gridTemplateColumns: 'repeat(' + columns + ', minmax(0,1fr))' }}
            onWheel={pauseFollow}
            onTouchMove={pauseFollow}
          >
            {items.map((item, index) => (
              <button
                key={item.name}
                type="button"
                ref={index === active ? selected : null}
                aria-current={index === active ? 'true' : undefined}
                title={
                  item.label +
                  zh(' · 点击跳转，右键删除', ' · Click to seek, right-click to delete')
                }
                onClick={() => onSeek(index)}
                onContextMenu={(event) => {
                  event.preventDefault()
                  onDelete(item)
                }}
                className="player-shot"
              >
                <img src={item.url} loading="lazy" decoding="async" draggable={false} alt="" />
                <span>{item.label}</span>
              </button>
            ))}
          </div>
        ) : (
          <div className="m-auto p-3 text-center text-sm leading-6">
            {loading ? (
              zh('加载中…', 'Loading…')
            ) : error ? (
              <button type="button" onClick={refresh}>
                {zh('加载失败，点击重试', 'Failed to load. Retry')}
              </button>
            ) : (
              <>
                <div>{zh('暂无截图', 'No screenshots yet')}</div>
                {captureKey &&
                  zh('按 ' + captureKey + ' 键截图', 'Press ' + captureKey + ' to capture')}
              </>
            )}
          </div>
        )}
      </aside>
    </>
  )
}
