import { useStore, videoSelectionKey } from '@/store'
import { useShallow } from 'zustand/react/shallow'
import { useState, useMemo, useEffect, useCallback } from 'react'
import { zh } from '@/utils/i18n'
import { getErrorMessage } from '@/utils/errors'
import { resolveEntity } from '@/state/entities/library'

export default function useVideoSelection({
  bulkPlaybackEnabled,
  ensurePlaylistAvailable,
  showCenterToast,
  showToast,
  playVideos,
}) {
  const { selectedVideoIds, videos, selectedVideoMeta, entities } = useStore(
    useShallow((state) => ({
      selectedVideoIds: state.selectedVideoIds,
      videos: state.videos,
      selectedVideoMeta: state.selectedVideoMeta,
      entities: state.entities,
    }))
  )
  const [selectionOpsOpen, setSelectionOpsOpen] = useState(false)

  const [selectionScrapeOpen, setSelectionScrapeOpen] = useState(false)

  const [selectionTagsOpen, setSelectionTagsOpen] = useState(false)

  const [selectionTagSaving, setSelectionTagSaving] = useState(false)

  const [selectionTagAction, setSelectionTagAction] = useState('add')

  const [selectionTagChoices, setSelectionTagChoices] = useState([])

  const [selectionJavTagsOpen, setSelectionJavTagsOpen] = useState(false)

  const [selectionJavTagChoices, setSelectionJavTagChoices] = useState([])

  const [selectionJavTagSaving, setSelectionJavTagSaving] = useState(false)

  const [selectionPlaying, setSelectionPlaying] = useState(false)

  const [selectionDeleting, setSelectionDeleting] = useState(false)

  const [videoBulkActionBusy, setVideoBulkActionBusy] = useState(false)

  const selectedCount = useMemo(() => selectedVideoIds.size, [selectedVideoIds])

  const selectedList = useMemo(() => {
    const keys = Array.from(selectedVideoIds)
    return keys.map((key) => {
      const current = videos.find((item) => videoSelectionKey(item) === String(key))
      const meta = selectedVideoMeta?.[key]
      const labelFromMeta = meta && typeof meta === 'object' ? meta.label : meta
      const videoId = Number(meta && typeof meta === 'object' ? meta.video_id : current?.id)
      const locationId = Number(
        meta && typeof meta === 'object' ? meta.location_id : current?.location_id
      )
      const v =
        current || resolveEntity(entities, 'video', { id: videoId, location_id: locationId })
      const javId = Number('jav_id' in v ? v.jav_id : meta?.jav_id)
      const javCode = String(
        v.jav?.code ||
          (javId === Number(meta?.jav_id) ? meta?.jav_code : '') ||
          v.locations?.[0]?.jav?.code ||
          ''
      ).trim()
      return {
        id: key,
        label: v?.filename || v?.path || labelFromMeta || `#${key}`,
        video: v,
        video_id: Number.isFinite(videoId) && videoId > 0 ? videoId : null,
        location_id: Number.isFinite(locationId) && locationId > 0 ? locationId : null,
        jav_id: Number.isFinite(javId) && javId > 0 ? javId : null,
        jav_code: javCode,
      }
    })
  }, [selectedVideoIds, videos, selectedVideoMeta, entities])

  const selectedJavIds = useMemo(
    () =>
      Array.from(
        new Set(
          selectedList
            .map((item) => Number(item?.jav_id || item?.video?.jav_id))
            .filter((id) => Number.isFinite(id) && id > 0)
        )
      ),
    [selectedList]
  )

  const selectedJavVideoCount = useMemo(
    () => selectedList.filter((item) => Number(item?.jav_id) > 0).length,
    [selectedList]
  )

  useEffect(() => {
    if (selectedCount !== 0) return
    setSelectionOpsOpen(false)
    setSelectionScrapeOpen(false)
    setSelectionTagsOpen(false)
    setSelectionJavTagsOpen(false)
    setSelectionTagAction('add')
    setSelectionTagChoices([])
    setSelectionJavTagChoices([])
    setSelectionJavTagSaving(false)
  }, [selectedCount])

  const handleRemoveSelectedVideo = useCallback((key) => {
    if (!key) return
    useStore.setState((state) => {
      const normalizedKey = String(key)
      const nextIds = new Set(state.selectedVideoIds || [])
      const nextMeta = { ...(state.selectedVideoMeta || {}) }
      nextIds.delete(normalizedKey)
      delete nextMeta[normalizedKey]
      return {
        selectedVideoIds: nextIds,
        selectedVideoMeta: nextMeta,
      }
    })
  }, [])

  const handlePlaySelection = useCallback(async () => {
    if (selectionPlaying || !bulkPlaybackEnabled) return
    if (!ensurePlaylistAvailable()) return
    const targets = selectedList.map((item) => ({
      ...item.video,
      id: item.video_id || item.video?.id,
      location_id: item.location_id || item.video?.location_id,
      filename: item.label || item.video?.filename,
    }))
    setSelectionPlaying(true)
    try {
      if (await playVideos(targets)) setSelectionOpsOpen(false)
    } catch (err) {
      console.error(zh('批量播放失败', 'Batch playback failed'), err)
      showCenterToast(getErrorMessage(err))
    } finally {
      setSelectionPlaying(false)
    }
  }, [
    ensurePlaylistAvailable,
    bulkPlaybackEnabled,
    selectedList,
    selectionPlaying,
    showCenterToast,
    playVideos,
  ])

  const handleSaveSelectionScrape = async (ids, mode) => {
    const { updated } = await useStore.getState().saveVideoScrapeSettingsBatch(ids, mode)
    setSelectionScrapeOpen(false)
    setSelectionOpsOpen(false)
    showToast(
      zh(`已更新 ${updated} 个视频的刮削设置`, `Updated scrape settings for ${updated} videos`)
    )
  }

  const handleDeleteSelection = useCallback(async () => {
    if (selectionDeleting) return
    const targets = selectedList
      .map((item) => {
        const videoId = Number(item?.video_id || item?.video?.id)
        const locationId = Number(item?.location_id || item?.video?.location_id)
        if (
          !Number.isFinite(videoId) ||
          videoId <= 0 ||
          !Number.isFinite(locationId) ||
          locationId <= 0
        ) {
          return null
        }
        return {
          key: item.id,
          label: item.label || `#${videoId}`,
          videoId,
          locationId,
        }
      })
      .filter(Boolean)
    const skipped = Math.max(0, selectedList.length - targets.length)
    if (targets.length === 0) {
      showCenterToast(
        zh('无法删除：所选视频缺少文件位置', 'Cannot delete: selected videos have no file location')
      )
      return
    }
    const confirmMessage =
      skipped > 0
        ? zh(
            `确定删除 ${targets.length} 个可删除视频文件吗？${skipped} 项缺少文件位置，将跳过。`,
            `Delete ${targets.length} deletable video files? ${skipped} selected items have no file location and will be skipped.`
          )
        : zh(
            `确定删除所选 ${targets.length} 个视频文件吗？`,
            `Delete the selected ${targets.length} video files?`
          )
    if (!window.confirm(confirmMessage)) return

    setSelectionDeleting(true)
    try {
      const { deletedKeys, failed } = await useStore.getState().deleteVideos(targets)
      if (failed.length > 0) {
        showCenterToast(zh(failed[0].error_zh, failed[0].error_en))
      } else if (skipped > 0) {
        showCenterToast(
          zh(
            `已删除 ${deletedKeys.length} 个视频，跳过 ${skipped} 项`,
            `Deleted ${deletedKeys.length} videos, skipped ${skipped} items`
          )
        )
      } else {
        setSelectionOpsOpen(false)
        showToast(zh(`已删除 ${deletedKeys.length} 个视频`, `Deleted ${deletedKeys.length} videos`))
      }
    } catch (error) {
      showCenterToast(getErrorMessage(error))
    } finally {
      setSelectionDeleting(false)
    }
  }, [selectedList, selectionDeleting, showCenterToast, showToast])

  const handleSelectionTagsClose = () => {
    setSelectionTagsOpen(false)
    setSelectionTagAction('add')
    setSelectionTagChoices([])
  }

  const handleSelectionTagChoiceToggle = (tagId, checked) => {
    setSelectionTagChoices((prev) => {
      const set = new Set(prev)
      if (checked) set.add(String(tagId))
      else set.delete(String(tagId))
      return Array.from(set)
    })
  }

  const handleApplySelectionTags = async () => {
    const ids = selectionTagChoices.map((t) => Number(t)).filter(Boolean)
    const selectedKeys = Array.from(selectedVideoIds)
    const vidIds = Array.from(
      new Set(
        selectedKeys
          .map((key) => {
            const meta = selectedVideoMeta?.[key]
            const raw = meta && typeof meta === 'object' ? meta.video_id : key
            const parsed = Number(raw)
            return Number.isFinite(parsed) && parsed > 0 ? parsed : null
          })
          .filter(Boolean)
      )
    )
    if (!ids.length || !vidIds.length || selectionTagSaving) return
    setSelectionTagSaving(true)
    try {
      await useStore.getState().saveVideoTags(vidIds, ids, selectionTagAction)
      handleSelectionTagsClose()
      setSelectionOpsOpen(false)
    } catch (err) {
      console.error(`${selectionTagAction} tags for selection failed`, err)
      showCenterToast(getErrorMessage(err))
    } finally {
      setSelectionTagSaving(false)
    }
  }

  const handleSelectionJavTagsClose = () => {
    if (selectionJavTagSaving) return
    setSelectionJavTagsOpen(false)
    setSelectionJavTagChoices([])
  }

  const handleSelectionJavTagChoiceToggle = (tagId, checked) => {
    setSelectionJavTagChoices((current) => {
      const next = new Set(current)
      if (checked) next.add(String(tagId))
      else next.delete(String(tagId))
      return Array.from(next)
    })
  }

  const handleApplySelectionJavTags = async () => {
    const tagIds = selectionJavTagChoices
      .map((tagId) => Number(tagId))
      .filter((tagId) => Number.isFinite(tagId) && tagId > 0)
    if (tagIds.length === 0 || selectedJavIds.length === 0) return

    setSelectionJavTagSaving(true)
    try {
      await useStore.getState().addJavTags(selectedJavIds, tagIds)
      const skipped = Math.max(0, selectedCount - selectedJavVideoCount)
      showToast(
        skipped > 0
          ? zh(
              `已给 ${selectedJavIds.length} 个 JAV 添加标签，跳过 ${skipped} 个未关联 JAV 的视频`,
              `Added tags to ${selectedJavIds.length} JAV items; skipped ${skipped} videos without JAV links`
            )
          : zh(
              `已给 ${selectedJavIds.length} 个 JAV 添加标签`,
              `Added tags to ${selectedJavIds.length} JAV items`
            )
      )
      setSelectionJavTagsOpen(false)
      setSelectionOpsOpen(false)
      setSelectionJavTagChoices([])
    } catch (err) {
      console.error('add JAV tags for selection failed', err)
      showCenterToast(getErrorMessage(err))
    } finally {
      setSelectionJavTagSaving(false)
    }
  }

  const handleSelectVideoPage = useCallback(() => {
    const count = useStore.getState().selectVideoPage()
    if (count > 0) {
      showToast(zh(`已选择本页 ${count} 个视频`, `Selected ${count} videos on this page`))
    }
  }, [showToast])
  const handleDeselectVideoPage = useStore((state) => state.deselectVideoPage)

  const handleDeselectAllVideos = useCallback(async () => {
    if (videoBulkActionBusy) return
    setVideoBulkActionBusy(true)
    try {
      await useStore.getState().deselectAllVideos()
    } catch (err) {
      showCenterToast(getErrorMessage(err))
    } finally {
      setVideoBulkActionBusy(false)
    }
  }, [showCenterToast, videoBulkActionBusy])

  const handleSelectAllVideos = useCallback(async () => {
    if (videoBulkActionBusy) return
    setVideoBulkActionBusy(true)
    try {
      const count = await useStore.getState().selectAllVideos()
      if (count > 0) {
        showToast(zh(`已选择全部 ${count} 个视频`, `Selected all ${count} videos`))
      }
    } catch (err) {
      showCenterToast(getErrorMessage(err))
    } finally {
      setVideoBulkActionBusy(false)
    }
  }, [showCenterToast, showToast, videoBulkActionBusy])

  const handlePlayVideoPage = useCallback(async () => {
    if (selectionPlaying || videoBulkActionBusy || !bulkPlaybackEnabled) return
    setSelectionPlaying(true)
    try {
      await playVideos(videos)
    } catch (err) {
      showCenterToast(getErrorMessage(err))
    } finally {
      setSelectionPlaying(false)
    }
  }, [
    bulkPlaybackEnabled,
    playVideos,
    selectionPlaying,
    showCenterToast,
    videoBulkActionBusy,
    videos,
  ])

  const handlePlayAllVideos = useCallback(async () => {
    if (selectionPlaying || videoBulkActionBusy || !bulkPlaybackEnabled) return
    if (!ensurePlaylistAvailable()) return
    setSelectionPlaying(true)
    setVideoBulkActionBusy(true)
    try {
      await useStore.getState().playAllVideos(playVideos)
    } catch (err) {
      showCenterToast(getErrorMessage(err))
    } finally {
      setVideoBulkActionBusy(false)
      setSelectionPlaying(false)
    }
  }, [
    ensurePlaylistAvailable,
    bulkPlaybackEnabled,
    playVideos,
    selectionPlaying,
    showCenterToast,
    videoBulkActionBusy,
  ])
  return {
    selectionOpsOpen,
    setSelectionOpsOpen,
    selectionScrapeOpen,
    setSelectionScrapeOpen,
    handleSaveSelectionScrape,
    selectionTagsOpen,
    setSelectionTagsOpen,
    selectionTagSaving,
    selectionTagAction,
    setSelectionTagAction,
    selectionTagChoices,
    setSelectionTagChoices,
    selectionJavTagsOpen,
    setSelectionJavTagsOpen,
    selectionJavTagChoices,
    setSelectionJavTagChoices,
    selectionJavTagSaving,
    selectionPlaying,
    selectionDeleting,
    videoBulkActionBusy,
    selectedCount,
    selectedList,
    selectedJavIds,
    handleRemoveSelectedVideo,
    handlePlaySelection,
    handleDeleteSelection,
    handleSelectionTagsClose,
    handleSelectionTagChoiceToggle,
    handleApplySelectionTags,
    handleSelectionJavTagsClose,
    handleSelectionJavTagChoiceToggle,
    handleApplySelectionJavTags,
    handleSelectVideoPage,
    handleDeselectVideoPage,
    handleDeselectAllVideos,
    handleSelectAllVideos,
    handlePlayVideoPage,
    handlePlayAllVideos,
  }
}
