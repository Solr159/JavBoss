import SwapVertIcon from '@mui/icons-material/SwapVert'
import { Popover } from '@mui/material'
import { useState } from 'react'
import JavGrid from '@/features/jav/components/JavGrid'
import JavIdolSidebar from '@/features/jav/components/JavIdolSidebar'
import BulkPlaybackMenu from '@/features/playback/components/BulkPlaybackMenu'
import Pagination from '@/shared/ui/Pagination'
import WaterfallLoader from '@/shared/ui/WaterfallLoader'
import { JAV_SORT_OPTIONS, findSortOption, reverseSortValue, sortLabelParts } from '@/constants/jav'
import { zh } from '@/utils/i18n'

function SortText({ option, value, className = '' }) {
  const parts = sortLabelParts(option, value, zh)

  return (
    <span className={`truncate font-semibold ${className}`}>
      <span>{parts.label}</span>
      <span className="font-normal text-gray-500 dark:text-ui-faint">{parts.separator}</span>
      <span className="font-normal text-gray-500 dark:text-ui-faint">{parts.direction}</span>
    </span>
  )
}

export default function JavView({
  list,
  selection,
  cardActions,
  buildJavUrl,
  javResolvedSort,
  javSortSource,
  setJavTempSort,
  bulkPlaybackEnabled,
  javGridColumns,
  javTitleMaxRows,
  javIdolTagMaxRows,
  javTagMaxRows,
  onWaterfallModeChange,
}) {
  const {
    page: javPage,
    lastPage: javLastPage,
    totalItems: javTotal,
    hasPrev: javHasPrev,
    hasNext: javHasNext,
    loading: javLoading,
    randomMode: javRandomMode,
    items: javItems,
    setPage: setJavPage,
    waterfallMode,
    onLoadMore,
    loadingMore,
    hasMore,
  } = list
  const { selectedIds, toggle, playPage, playAll, busy } = selection
  const [sortAnchorEl, setSortAnchorEl] = useState(null)
  const effectiveSort = javResolvedSort
  const currentOption = findSortOption(JAV_SORT_OPTIONS, effectiveSort) || JAV_SORT_OPTIONS[0]
  const activeWaterfallMode = waterfallMode && !javRandomMode

  const isOptionActive = (option) => {
    return findSortOption([option], effectiveSort)
  }

  const openSortMenu = (event) => {
    setSortAnchorEl(event.currentTarget)
  }

  const closeSortMenu = () => {
    setSortAnchorEl(null)
  }

  return (
    <div className="jav-list-layout">
      <JavIdolSidebar buildJavUrl={buildJavUrl} />
      <div className="jav-list-content min-w-0">
        <div className="jav-pagination-toolbar sticky-pagination mb-4">
          <Pagination
            page={javRandomMode ? 1 : javPage}
            lastPage={javRandomMode ? 1 : javLastPage}
            totalItems={javRandomMode ? javItems.length : javTotal}
            hasPrev={!javRandomMode && javHasPrev}
            hasNext={!javRandomMode && javHasNext}
            loading={javLoading}
            buildPageUrl={({ page: targetPage }) =>
              buildJavUrl({ page: targetPage, random: false })
            }
            onFirst={() => setJavPage(1)}
            onPrev={() => {
              if (javHasPrev) setJavPage(javPage - 1)
            }}
            onGoToPage={(p) => setJavPage(p)}
            onNext={() => {
              if (javHasNext) setJavPage(javPage + 1)
            }}
            onLast={() => setJavPage(javLastPage)}
            waterfallMode={waterfallMode}
            onWaterfallModeChange={onWaterfallModeChange}
            totalItemsAction={
              <BulkPlaybackMenu
                label={zh('批量播放', 'Bulk playback')}
                hasItems={Number(javRandomMode ? javItems.length : javTotal) > 0}
                pageSelectable={javItems.some((item) => Number(item?.id) > 0)}
                busy={busy || javLoading}
                bulkPlaybackEnabled={bulkPlaybackEnabled}
                onPlayPage={playPage}
                onPlayAll={playAll}
              />
            }
          />
          <div className="flex justify-end">
            {!javRandomMode && (
              <div className="pagination-sort-group flex items-center">
                <span className="pagination-sort-label text-gray-500 dark:text-ui-faint">
                  {zh('排序', 'Sort')}
                </span>
                <button
                  type="button"
                  onClick={openSortMenu}
                  aria-haspopup="dialog"
                  aria-expanded={Boolean(sortAnchorEl)}
                  aria-label={zh('修改当前 JAV 排序方式', 'Change current JAV sort')}
                  className="pagination-sort-button"
                >
                  <SortText option={currentOption} value={effectiveSort} />
                  <span aria-hidden="true" className="pagination-sort-caret" />
                </button>
              </div>
            )}
            <Popover
              open={Boolean(sortAnchorEl)}
              anchorEl={sortAnchorEl}
              onClose={closeSortMenu}
              disableScrollLock
              anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
              transformOrigin={{ vertical: 'top', horizontal: 'right' }}
            >
              <div className="pagination-sort-menu">
                {javSortSource === 'temporary' ? (
                  <button
                    type="button"
                    onClick={() => {
                      closeSortMenu()
                      setJavTempSort?.('')
                    }}
                    className="w-full border-b border-slate-100 px-3 py-2 text-left text-xs font-medium text-ui-primary-hover hover:bg-blue-50 dark:border-ui-border dark:text-blue-300 dark:hover:bg-ui-blue-hover"
                  >
                    {zh('恢复自动排序', 'Restore automatic sort')}
                  </button>
                ) : null}
                {JAV_SORT_OPTIONS.map((option) => {
                  const active = isOptionActive(option)
                  const displayValue = active ? effectiveSort : option.defaultValue
                  return (
                    <div
                      key={option.base}
                      className={`pagination-sort-row ${
                        active
                          ? 'bg-blue-50 text-ui-primary-hover dark:bg-ui-blue-surface dark:text-blue-300'
                          : 'text-gray-700 hover:bg-gray-50 dark:text-ui-secondary dark:hover:bg-ui-hover'
                      }`}
                    >
                      <button
                        type="button"
                        onClick={() => {
                          closeSortMenu()
                          setJavTempSort?.(displayValue)
                        }}
                        className="pagination-sort-option"
                      >
                        <SortText option={option} value={displayValue} />
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          closeSortMenu()
                          setJavTempSort?.(
                            reverseSortValue([option], displayValue, option.defaultValue)
                          )
                        }}
                        className="pagination-sort-reverse"
                        title={zh('反转排序', 'Reverse sort')}
                        aria-label={zh(
                          `反转${option.label[0]}排序`,
                          `Reverse ${option.label[1]} sort`
                        )}
                      >
                        <SwapVertIcon fontSize="inherit" />
                      </button>
                    </div>
                  )
                })}
              </div>
            </Popover>
          </div>
        </div>
        {javLoading ? (
          <div className="flex min-h-[200px] items-center justify-center rounded border border-dashed border-gray-200 text-gray-500 dark:border-ui-border dark:text-ui-faint">
            {zh('加载中…', 'Loading...')}
          </div>
        ) : (
          <div>
            <JavGrid
              items={javItems}
              selectedIds={selectedIds}
              onToggleSelect={toggle}
              selectionDisabled={busy}
              columns={javGridColumns}
              titleMaxRows={javTitleMaxRows}
              idolTagMaxRows={javIdolTagMaxRows}
              tagMaxRows={javTagMaxRows}
              buildJavUrl={buildJavUrl}
              {...cardActions}
            />
          </div>
        )}
        <WaterfallLoader
          enabled={activeWaterfallMode && !javLoading}
          hasMore={hasMore}
          loading={loadingMore}
          onLoadMore={onLoadMore}
        />
      </div>
    </div>
  )
}
