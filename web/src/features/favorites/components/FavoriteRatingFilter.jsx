import { useId, useRef, useState } from 'react'
import { Button, Divider, MenuItem, MenuList, Popover, Slider } from '@mui/material'
import CheckBoxRoundedIcon from '@mui/icons-material/CheckBoxRounded'
import CheckBoxOutlineBlankRoundedIcon from '@mui/icons-material/CheckBoxOutlineBlankRounded'
import ExpandMoreRoundedIcon from '@mui/icons-material/ExpandMoreRounded'
import FavoriteBorderRoundedIcon from '@mui/icons-material/FavoriteBorderRounded'
import FavoriteRoundedIcon from '@mui/icons-material/FavoriteRounded'
import { JAV_FAVORITE_RATINGS } from '@/constants/jav'
import { zh } from '@/utils/i18n'

const descendingRatings = [...JAV_FAVORITE_RATINGS].reverse()

const actionStyle = {
  minWidth: 0,
  minHeight: 24,
  textTransform: 'none',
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

function RatingOptions({ ratings, onChange }) {
  const [draft, setDraft] = useState(null)
  // MUI also commits a thumb click without movement. Keep disjoint selections intact.
  const rangeChanged = useRef(false)
  const range = draft ?? [ratings[0] ?? 0.5, ratings.at(-1) ?? 5]
  const selected = draft ? ratingsInRange(draft) : ratings
  const continuous = selected.length === (range[1] - range[0]) * 2 + 1

  return (
    <>
      <div className="flex items-center justify-between">
        <Button
          disabled={ratings.length === JAV_FAVORITE_RATINGS.length}
          onClick={() => onChange(JAV_FAVORITE_RATINGS)}
          sx={actionStyle}
        >
          {zh('全选', 'Select all')}
        </Button>
        <Button disabled={!ratings.length} onClick={() => onChange([])} sx={actionStyle}>
          {zh('清空', 'Clear')}
        </Button>
      </div>
      <div className="flex items-center px-2.5 pt-3.5">
        <Slider
          value={range}
          min={0.5}
          max={5}
          step={0.5}
          shiftStep={0.5}
          track={continuous ? 'normal' : false}
          valueLabelDisplay="on"
          valueLabelFormat={(value, index) => {
            if (range[0] === range[1] && index === 1) return ''
            if (range[1] - range[0] !== 0.5) return value
            return (
              <span className={`inline-block ${index === 0 ? '-translate-x-1' : 'translate-x-1'}`}>
                {value}
              </span>
            )
          }}
          getAriaLabel={(index) =>
            index === 0
              ? zh('最低喜爱度', 'Minimum favorite rating')
              : zh('最高喜爱度', 'Maximum favorite rating')
          }
          onChange={(_, next) => {
            rangeChanged.current = true
            setDraft(next)
          }}
          onChangeCommitted={(_, next) => {
            if (!rangeChanged.current) return
            rangeChanged.current = false
            setDraft(null)
            onChange(ratingsInRange(next))
          }}
          sx={{
            height: 3,
            py: 1.5,
            '& .MuiSlider-valueLabel': {
              top: -6,
              p: 0,
              bgcolor: 'transparent',
              color: 'var(--theme-blue-text, #2563eb)',
              fontSize: 9,
              fontVariantNumeric: 'tabular-nums',
              lineHeight: 1.2,
              pointerEvents: 'none',
            },
            '& .MuiSlider-thumb': {
              width: 10,
              height: 10,
              border: '2px solid currentColor',
              bgcolor: selected.length ? 'currentColor' : 'background.paper',
            },
            '& .MuiSlider-thumb::after': { width: 16, height: 16 },
          }}
        />
      </div>
      <Divider className="!mx-1 !mb-1" />
      <MenuList
        aria-label={zh('喜爱度分值', 'Favorite rating values')}
        dense
        disablePadding
        sx={{ display: 'grid', rowGap: 0.25 }}
      >
        {descendingRatings.map((rating) => {
          const checked = selected.includes(rating)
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
      </MenuList>
    </>
  )
}

function ratingsInRange([min, max]) {
  return JAV_FAVORITE_RATINGS.filter((value) => value >= min && value <= max)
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
        aria-haspopup="dialog"
        aria-controls={anchor ? menuId : undefined}
        aria-expanded={Boolean(anchor)}
      >
        <ExpandMoreRoundedIcon fontSize="small" />
      </button>
      <Popover
        anchorEl={anchor}
        open={Boolean(anchor)}
        onClose={() => setAnchor(null)}
        disableScrollLock
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
        transformOrigin={{ vertical: 'top', horizontal: 'center' }}
        slotProps={{
          paper: {
            id: menuId,
            role: 'dialog',
            'aria-label': menuLabel,
            sx: {
              p: 0.75,
              mt: 0.75,
              minWidth: 112,
              width: 'max-content',
              // Let the toolbar menu scroll before MUI shifts it over its trigger.
              maxHeight: compact ? undefined : 'calc(100dvh - var(--topbar-height) - 16px)',
              scrollbarWidth: 'thin',
              border: 1,
              borderColor: 'divider',
              borderRadius: 2.5,
              boxShadow: '0 6px 20px rgba(15, 23, 42, 0.14)',
            },
          },
        }}
      >
        <RatingOptions ratings={ratings} onChange={onChange} />
      </Popover>
    </div>
  )
}
