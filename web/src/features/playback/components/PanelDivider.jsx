import { zh } from '@/utils/i18n'

export default function PanelDivider({ resize, playlist = false }) {
  const label = playlist
    ? zh('调整播放列表宽度', 'Resize playlist')
    : zh('调整截图面板宽度', 'Resize screenshots')
  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      aria-controls={playlist ? 'browser-playlist' : 'browser-screenshots'}
      data-playlist-resize={playlist || undefined}
      title={label}
      className={`group flex w-2 shrink-0 cursor-col-resize touch-none select-none items-center justify-center hover:bg-white/5 ${resize.dragging ? 'bg-white/5' : ''}`}
      {...resize.separatorProps}
    >
      <span
        className={`h-8 w-0.5 rounded-full group-hover:bg-sky-400 ${resize.dragging ? 'bg-sky-400' : 'bg-slate-700'}`}
      />
    </div>
  )
}
