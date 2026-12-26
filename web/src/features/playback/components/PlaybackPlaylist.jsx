import { useEffect, useRef } from 'react'
import PlayArrowRoundedIcon from '@mui/icons-material/PlayArrowRounded'
import { getVideoDisplayName } from '@/utils/display'
import { zh } from '@/utils/i18n'
import PanelDivider from '@/features/playback/components/PanelDivider'

export default function PlaybackPlaylist({ items, currentIndex, onSelect, resize }) {
  const activeRef = useRef(null)
  useEffect(() => {
    activeRef.current?.scrollIntoView({ block: 'nearest' })
  }, [currentIndex, items])

  return (
    <>
      <aside
        style={{ width: resize.width }}
        id="browser-playlist"
        aria-label={zh('播放列表', 'Playlist')}
        className="player-playlist flex h-full min-h-0 min-w-0 shrink-0 flex-col overflow-hidden"
      >
        <h3 className="flex h-8 shrink-0 items-center justify-between gap-2 border-b border-zinc-200/40 px-2 text-[11px] font-medium leading-4 text-zinc-600 dark:border-white/5 dark:text-slate-300">
          <span>{zh('播放列表', 'Playlist')}</span>
          <span className="rounded bg-zinc-200 px-1.5 tabular-nums text-zinc-500 dark:bg-white/5 dark:text-slate-400">
            {items.length}
          </span>
        </h3>
        <ol className="min-h-0 flex-1 space-y-0.5 overflow-y-auto p-1">
          {items.map((item, index) => {
            const active = index === currentIndex
            const title = getVideoDisplayName(item)
            return (
              <li key={`${item.id}-${item.location_id || 0}-${index}`}>
                <button
                  ref={active ? activeRef : null}
                  type="button"
                  aria-current={active ? 'true' : undefined}
                  title={title}
                  onClick={() => onSelect?.(index)}
                  className={`player-playlist-item flex w-full items-center gap-1.5 rounded-md px-1.5 py-1 text-left text-[11px] leading-4 ${active ? 'is-active font-medium' : ''}`}
                >
                  <span
                    className="player-playlist-number flex min-w-4 shrink-0 items-center justify-center whitespace-nowrap tabular-nums"
                    style={{ width: `${String(items.length).length + 1}ch` }}
                  >
                    {active ? (
                      <PlayArrowRoundedIcon sx={{ fontSize: 14 }} />
                    ) : (
                      String(index + 1).padStart(2, '0')
                    )}
                  </span>
                  <span className="min-w-0 truncate">{title}</span>
                </button>
              </li>
            )
          })}
        </ol>
      </aside>
      <PanelDivider resize={resize} playlist />
    </>
  )
}
