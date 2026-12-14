import { zh } from '@/utils/i18n'

export default function UncensoredBadge({ portrait = false }) {
  return (
    <span
      className={`whitespace-nowrap rounded bg-rose-100 px-1 py-1 font-medium leading-none text-rose-700 [text-box:trim-both_cap_alphabetic] dark:bg-rose-900 dark:text-rose-300 ${portrait ? 'text-[10px]' : 'text-[12px]'}`}
    >
      {zh('无码', 'Uncensored')}
    </span>
  )
}
