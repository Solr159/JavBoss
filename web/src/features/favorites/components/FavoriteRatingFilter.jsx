import { useId, useState } from 'react'
import { Divider, Menu, MenuItem } from '@mui/material'
import CheckBoxRoundedIcon from '@mui/icons-material/CheckBoxRounded'
import CheckBoxOutlineBlankRoundedIcon from '@mui/icons-material/CheckBoxOutlineBlankRounded'
import ExpandMoreRoundedIcon from '@mui/icons-material/ExpandMoreRounded'
import FavoriteBorderRoundedIcon from '@mui/icons-material/FavoriteBorderRounded'
import FavoriteRoundedIcon from '@mui/icons-material/FavoriteRounded'
import { JAV_FAVORITE_RATINGS } from '@/constants/jav'
import { zh } from '@/utils/i18n'

const descendingRatings = [...JAV_FAVORITE_RATINGS].reverse()

const actionStyle = {
  minHeight: 24,
  px: 0.625,
  py: 0,
  borderRadius: 1.25,
  fontSize: 11.5,
  color: 'var(--theme-blue-text, #2563eb)',
  '&.Mui-focusVisible': { bgcolor: 'transparent' },
  '&:focus-visible': {
    outline: '1px solid currentColor',
    outlineOffset: '-1px',
  },
  '&:hover': { bgcolor: 'var(--theme-blue-surface, #eff6ff)' },
}

export default function FavoriteRatingFilter({
  disabled = false,
  ratings,
  onChange,
  compact = false,
}) {
  const [anchor, setAnchor] = useState(null)
  const menuId = useId()
  const active = ratings.length > 0
  const allSelected = ratings.length === JAV_FAVORITE_RATINGS.length
  const toggleLabel = active
    ? zh('清除喜爱度筛选', 'Clear favorite rating filter')
    : zh('筛选喜爱度 0.5–5', 'Filter by favorite rating 0.5–5')
  const menuLabel = zh('选择喜爱度', 'Select favorite ratings')

  return (
    <div
      className={`favorite-rating-filter filter-action-button relative ${compact ? '!h-8' : ''} ${active ? 'filter-action-button--active' : ''} ${disabled ? 'opacity-50' : ''}`}
    >
      <button
        type="button"
        className="relative z-10 -m-0.5 inline-flex rounded-full p-0.5 enabled:hover:bg-black/5 dark:enabled:hover:bg-white/10"
        onClick={() => onChange(active ? [] : JAV_FAVORITE_RATINGS)}
        disabled={disabled}
        title={toggleLabel}
        aria-label={toggleLabel}
        aria-pressed={active}
      >
        {active ? (
          <FavoriteRoundedIcon className="text-amber-500" fontSize="small" />
        ) : (
          <FavoriteBorderRoundedIcon fontSize="small" />
        )}
      </button>
      <button
        type="button"
        className="inline-flex after:absolute after:-inset-px after:rounded-[9px]"
        onClick={(event) => setAnchor(event.currentTarget.parentElement)}
        disabled={disabled}
        title={menuLabel}
        aria-label={menuLabel}
        aria-haspopup="menu"
        aria-controls={anchor ? menuId : undefined}
        aria-expanded={Boolean(anchor)}
      >
        <ExpandMoreRoundedIcon fontSize="small" />
      </button>
      <Menu
        anchorEl={anchor}
        open={Boolean(anchor)}
        onClose={() => setAnchor(null)}
        disableScrollLock
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
        transformOrigin={{ vertical: 'top', horizontal: 'center' }}
        variant="menu"
        slotProps={{
          paper: {
            sx: {
              mt: 0.75,
              width: 112,
              border: 1,
              borderColor: 'divider',
              borderRadius: 2.5,
              boxShadow: '0 6px 20px rgba(15, 23, 42, 0.14)',
            },
          },
          list: {
            id: menuId,
            'aria-label': menuLabel,
            dense: true,
            sx: { display: 'grid', gridTemplateColumns: '1fr 1fr', rowGap: 0.25, p: 0.75 },
          },
        }}
      >
        <MenuItem
          disabled={allSelected}
          onClick={() => onChange(JAV_FAVORITE_RATINGS)}
          sx={{ ...actionStyle, justifySelf: 'start' }}
        >
          {zh('全选', 'Select all')}
        </MenuItem>
        <MenuItem
          disabled={!active}
          onClick={() => onChange([])}
          sx={{ ...actionStyle, justifySelf: 'end' }}
        >
          {zh('清空', 'Clear')}
        </MenuItem>
        <Divider component="li" className="col-span-2 !mx-1 !my-0.5" />
        {descendingRatings.map((rating) => {
          const checked = ratings.includes(rating)
          return (
            <MenuItem
              key={rating}
              role="menuitemcheckbox"
              aria-checked={checked}
              selected={checked}
              onClick={() =>
                onChange(
                  JAV_FAVORITE_RATINGS.filter((value) =>
                    value === rating ? !checked : ratings.includes(value)
                  )
                )
              }
              sx={{
                gridColumn: '1 / -1',
                px: 1,
                gap: 1.5,
                minHeight: 30,
                borderRadius: 1.5,
                color: checked ? 'var(--theme-blue-text, #1d4ed8)' : 'text.secondary',
                fontSize: 13,
                fontWeight: 500,
                fontVariantNumeric: 'tabular-nums',
              }}
            >
              {checked ? (
                <CheckBoxRoundedIcon color="primary" sx={{ fontSize: 17 }} />
              ) : (
                <CheckBoxOutlineBlankRoundedIcon sx={{ fontSize: 17, color: 'text.disabled' }} />
              )}
              {rating}
            </MenuItem>
          )
        })}
      </Menu>
    </div>
  )
}
