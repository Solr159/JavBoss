import { useEffect, useState } from 'react'
import { Autocomplete, Button, MenuItem, TextField } from '@mui/material'
import AppModal from '@/shared/ui/AppModal'
import { compactFieldSx, compactMenuSlots } from '@/shared/ui/compactFields'
import { useStore } from '@/store'
import { fetchJavSeriesOptions, fetchJavStudioOptions } from '@/features/jav/api'
import { getSeriesDisplayName, preferChineseSeries } from '@/features/jav/titleTranslation'
import { findJavEditOptionByName, isJavEditDraft, javEditDraft } from '@/utils/javEdit'
import { zh } from '@/utils/i18n'
import {
  buildStudioSearchText,
  fetchAllJavEditOptions,
  filterOptionsByName,
} from '@/features/jav/components/JavEditorFields'

function MetadataPicker({ series = false, value, onChange, disabled }) {
  const translate = useStore((state) => preferChineseSeries(state.config))
  const revision = useStore((state) => state.optionsRevision)
  const [items, setItems] = useState(null)
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    let active = true
    fetchAllJavEditOptions(series ? fetchJavSeriesOptions : fetchJavStudioOptions)
      .then((options) => {
        if (active) setItems(options)
      })
      .catch(() => {
        if (active) setFailed(true)
      })
    return () => {
      active = false
    }
  }, [series, revision])

  const optionLabel = (option) => (series ? getSeriesDisplayName(option, translate) : option.name)
  const special = series
    ? [
        { id: 'unknown', name: zh('未知系列', 'Unknown series') },
        { id: 'none', name: zh('无系列', 'No series') },
      ]
    : [{ id: 'unknown', name: zh('未知片商', 'Unknown studio') }]
  return (
    <Autocomplete
      size="small"
      sx={{
        '& .MuiOutlinedInput-root.MuiInputBase-sizeSmall .MuiAutocomplete-input': {
          py: 0.25,
          pl: 0.75,
        },
        '& .MuiAutocomplete-popupIndicator svg': { fontSize: 20 },
      }}
      slotProps={{
        paper: { sx: { borderRadius: 2, fontSize: 13 } },
        listbox: {
          sx: {
            py: 0.5,
            '& .MuiAutocomplete-option': {
              minHeight: 32,
              px: 1.5,
              py: 0.75,
              overflowWrap: 'anywhere',
            },
          },
        },
      }}
      clearText={zh('不修改', 'No change')}
      openText={zh('展开', 'Open')}
      closeText={zh('收起', 'Close')}
      disabled={disabled || !items}
      options={[...special, ...(items || [])]}
      value={value}
      onChange={(_, option) => onChange(option)}
      isOptionEqualToValue={(option, selected) => option.id === selected.id}
      getOptionKey={(option) => option.id}
      getOptionLabel={optionLabel}
      filterOptions={(options, { inputValue }) => {
        const query = inputValue.trim()
        const matches = filterOptionsByName(
          options,
          query,
          series ? (item) => [item.name, item.zh_name].join(' ') : buildStudioSearchText
        ).slice(0, 100)
        if (
          query &&
          !findJavEditOptionByName(options, query, (item) => [
            item.name,
            ...(series ? [item.zh_name] : item.aliases || []),
          ])
        ) {
          matches.unshift(javEditDraft(query))
        }
        return matches
      }}
      renderOption={({ key, ...props }, option) => (
        <li key={key} {...props}>
          {isJavEditDraft(option.id)
            ? zh(`新建「${option.name}」`, `Create “${option.name}”`)
            : optionLabel(option)}
        </li>
      )}
      renderInput={(params) => (
        <TextField
          {...params}
          sx={compactFieldSx}
          label={series ? zh('系列', 'Series') : zh('片商', 'Studio')}
          slotProps={{ inputLabel: { ...params.InputLabelProps, shrink: true } }}
          placeholder={items || failed ? zh('不修改', 'No change') : zh('加载中…', 'Loading…')}
          error={failed}
          helperText={
            failed &&
            zh('加载失败，请重新打开批量编辑', 'Failed to load. Reopen bulk edit to retry.')
          }
        />
      )}
    />
  )
}

function metadataChanges(studio, series, movieType) {
  const changes = {}
  if (studio) {
    if (isJavEditDraft(studio.id)) changes.studio_name = studio.name
    else changes.studio_id = studio.id === 'unknown' ? 0 : studio.id
  }
  if (series) {
    if (series.id === 'none' || series.id === 'unknown') {
      changes.series_id = 0
      changes.no_series = series.id === 'none'
    } else if (isJavEditDraft(series.id)) changes.series_name = series.name
    else changes.series_id = series.id
  }
  if (movieType !== 'keep')
    changes.is_uncensored = movieType === 'unknown' ? null : movieType === 'uncensored'
  return changes
}

export default function JavSelectionMetadataModal({
  selectedCount,
  saving,
  error,
  onClose,
  onConfirm,
}) {
  const [studio, setStudio] = useState(null)
  const [series, setSeries] = useState(null)
  const [movieType, setMovieType] = useState('keep')
  const changes = metadataChanges(studio, series, movieType)
  return (
    <AppModal
      ariaLabel={zh('批量编辑', 'Bulk edit')}
      className="px-4"
      closeDisabled={saving}
      onClose={onClose}
      contentClassName="max-h-[90vh] w-full max-w-md overflow-y-auto rounded-xl bg-white p-5 shadow-xl dark:bg-ui-surface"
    >
      <h2 className="text-base font-semibold">{zh('批量编辑', 'Bulk edit')}</h2>
      <p className="mt-1 text-[13px] text-gray-500 dark:text-ui-faint">
        {zh(
          `已选择 ${selectedCount} 部 JAV，仅覆盖指定的字段。`,
          `Only the fields you choose will change for the ${selectedCount} selected items.`
        )}
      </p>
      <div className="my-5 grid gap-4">
        <MetadataPicker value={studio} onChange={setStudio} disabled={saving} />
        <MetadataPicker series value={series} onChange={setSeries} disabled={saving} />
        <TextField
          select
          sx={compactFieldSx}
          slotProps={{ select: { MenuProps: { slotProps: compactMenuSlots } } }}
          size="small"
          label={zh('影片类型', 'Movie type')}
          disabled={saving}
          value={movieType}
          onChange={(event) => setMovieType(event.target.value)}
        >
          <MenuItem value="keep">{zh('不修改', 'No change')}</MenuItem>
          <MenuItem value="censored">{zh('有码', 'Censored')}</MenuItem>
          <MenuItem value="uncensored">{zh('无码', 'Uncensored')}</MenuItem>
          <MenuItem value="unknown">{zh('未知', 'Unknown')}</MenuItem>
        </TextField>
      </div>
      {error && (
        <p role="alert" className="mb-4 text-sm text-red-500">
          {error}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button size="small" disabled={saving} onClick={onClose}>
          {zh('取消', 'Cancel')}
        </Button>
        <Button
          size="small"
          variant="contained"
          disabled={saving || !Object.keys(changes).length}
          onClick={() => onConfirm(changes)}
        >
          {saving
            ? zh('保存中…', 'Saving…')
            : zh(`应用到 ${selectedCount} 部`, `Apply to ${selectedCount}`)}
        </Button>
      </div>
    </AppModal>
  )
}
