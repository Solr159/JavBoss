import { useStore } from '@/store'
import { useShallow } from 'zustand/react/shallow'
import { useState, useCallback, useRef } from 'react'
import { fetchJavFavoriteSelection, fetchJavFavoriteGroupItems } from '@/features/favorites/api'
import { getErrorMessage } from '@/utils/errors'
import { createDefaultIdolProfileFilters } from '@/constants/jav'

export default function useFavoriteGroups({ saveScrollBeforeUrlStateChange, setJavSearchInput }) {
  const {
    loadJavFavoriteGroups,
    javTab,
    javFavoriteGroupId,
    studioFavoriteGroupId,
    seriesFavoriteGroupId,
    idolFavoriteGroupId,
    setJavFavoriteGroupId,
    setStudioFavoriteGroupId,
    setSeriesFavoriteGroupId,
    setIdolFavoriteGroupId,
    favoriteGroupsByType,
    favoriteGroupsLoadingByType,
    favoriteGroupsErrorByType,
  } = useStore(
    useShallow((state) => ({
      loadJavFavoriteGroups: state.loadJavFavoriteGroups,
      javTab: state.javTab,
      javFavoriteGroupId: state.javFavoriteGroupId,
      studioFavoriteGroupId: state.studioFavoriteGroupId,
      seriesFavoriteGroupId: state.seriesFavoriteGroupId,
      idolFavoriteGroupId: state.idolFavoriteGroupId,
      setJavFavoriteGroupId: state.setJavFavoriteGroupId,
      setStudioFavoriteGroupId: state.setStudioFavoriteGroupId,
      setSeriesFavoriteGroupId: state.setSeriesFavoriteGroupId,
      setIdolFavoriteGroupId: state.setIdolFavoriteGroupId,
      favoriteGroupsByType: state.favoriteGroupsByType,
      favoriteGroupsLoadingByType: state.favoriteGroupsLoadingByType,
      favoriteGroupsErrorByType: state.favoriteGroupsErrorByType,
    }))
  )
  const [idolFavoriteModalOpen, setIdolFavoriteModalOpen] = useState(false)

  const [idolFavoriteModalItem, setIdolFavoriteModalItem] = useState(null)

  const [favoriteModalEntityType, setFavoriteModalEntityType] = useState('idol')

  const [idolFavoriteSelectedIds, setIdolFavoriteSelectedIds] = useState([])

  const [idolFavoriteModalLoading, setIdolFavoriteModalLoading] = useState(false)

  const [idolFavoriteModalSaving, setIdolFavoriteModalSaving] = useState(false)

  const [idolFavoriteModalError, setIdolFavoriteModalError] = useState('')

  const [idolFavoriteManageOpen, setIdolFavoriteManageOpen] = useState(false)

  const [idolFavoriteManageEditGroupId, setIdolFavoriteManageEditGroupId] = useState(null)

  const [favoriteManageEntityType, setFavoriteManageEntityType] = useState('idol')

  const selectionRequest = useRef(0)
  const handleOpenFavoriteModal = useCallback(
    async (entityType, item) => {
      const type = ['jav', 'idol', 'studio', 'series'].includes(entityType) ? entityType : 'idol'
      const id = Number(item?.id)
      if (!Number.isFinite(id) || id <= 0) return
      const request = ++selectionRequest.current
      setFavoriteModalEntityType(type)
      setIdolFavoriteModalItem(item)
      setIdolFavoriteSelectedIds([])
      setIdolFavoriteModalError('')
      setIdolFavoriteModalOpen(true)
      setIdolFavoriteModalLoading(true)
      try {
        const [selectedIds] = await Promise.all([
          fetchJavFavoriteSelection(type, id),
          loadJavFavoriteGroups(type, { force: true }),
        ])
        if (request !== selectionRequest.current) return
        setIdolFavoriteSelectedIds(
          (selectedIds || []).map((value) => Number(value)).filter((value) => value > 0)
        )
      } catch (err) {
        if (request === selectionRequest.current) setIdolFavoriteModalError(getErrorMessage(err))
      } finally {
        if (request === selectionRequest.current) setIdolFavoriteModalLoading(false)
      }
    },
    [loadJavFavoriteGroups]
  )

  const handleOpenIdolFavoriteModal = useCallback(
    (idol) => handleOpenFavoriteModal('idol', idol),
    [handleOpenFavoriteModal]
  )

  const handleCloseIdolFavoriteModal = useCallback(() => {
    if (idolFavoriteModalSaving) return
    selectionRequest.current++
    setIdolFavoriteModalOpen(false)
    setIdolFavoriteModalItem(null)
    setFavoriteModalEntityType('idol')
    setIdolFavoriteSelectedIds([])
    setIdolFavoriteModalError('')
    setIdolFavoriteModalLoading(false)
  }, [idolFavoriteModalSaving])

  const activeFavoriteGroupId = useCallback(
    (entityType) => {
      switch (entityType) {
        case 'jav':
          return javFavoriteGroupId
        case 'studio':
          return studioFavoriteGroupId
        case 'series':
          return seriesFavoriteGroupId
        case 'idol':
        default:
          return idolFavoriteGroupId
      }
    },
    [idolFavoriteGroupId, javFavoriteGroupId, seriesFavoriteGroupId, studioFavoriteGroupId]
  )

  const setActiveFavoriteGroupId = useCallback(
    (entityType, groupId) => {
      switch (entityType) {
        case 'jav':
          setJavFavoriteGroupId(groupId)
          break
        case 'studio':
          setStudioFavoriteGroupId(groupId)
          break
        case 'series':
          setSeriesFavoriteGroupId(groupId)
          break
        case 'idol':
        default:
          setIdolFavoriteGroupId(groupId)
          break
      }
    },
    [
      setIdolFavoriteGroupId,
      setJavFavoriteGroupId,
      setSeriesFavoriteGroupId,
      setStudioFavoriteGroupId,
    ]
  )

  const handleFavoriteGroupSelect = useCallback(
    (entityType, groupId) => {
      const type = ['jav', 'idol', 'studio', 'series'].includes(entityType) ? entityType : 'idol'
      const parsedGroupId = Number(groupId)
      const nextGroupId = Number.isFinite(parsedGroupId) && parsedGroupId > 0 ? parsedGroupId : null
      const parsedCurrentGroupId = Number(activeFavoriteGroupId(type))
      const currentGroupId =
        Number.isFinite(parsedCurrentGroupId) && parsedCurrentGroupId > 0
          ? parsedCurrentGroupId
          : null
      if (currentGroupId === nextGroupId) return

      saveScrollBeforeUrlStateChange()
      useStore.getState().runNavigation(() => {
        useStore.getState().updateQuery({
          javSearchTerm: '',
          javIdolIds: [],
          javTags: [],
          javStudioId: null,
          javStudioName: '',
          javSeriesId: null,
          javSeriesName: '',
          javPrefix: '',
          javSoloOnly: false,
          javActorCounts: [],
          javMovieType: '',
          javFavoriteRatingEnabled: false,
          javFavoriteRatingMin: 0.5,
          javFavoriteRatingMax: 5,
          idolProfileFilters: createDefaultIdolProfileFilters(),
          javRandomMode: false,
          javRandomSeed: null,
        })
        setJavSearchInput(useStore.getState().javSearchTerm)
        setActiveFavoriteGroupId(type, nextGroupId)
      })
    },
    [
      activeFavoriteGroupId,
      saveScrollBeforeUrlStateChange,
      setActiveFavoriteGroupId,
      setJavSearchInput,
    ]
  )

  const handleCreateFavoriteGroup = useCallback(
    async (name, entityType = favoriteModalEntityType) => {
      const type = ['jav', 'idol', 'studio', 'series'].includes(entityType) ? entityType : 'idol'
      return useStore.getState().createFavoriteGroup(type, name)
    },
    [favoriteModalEntityType]
  )

  const handleSaveFavoriteGroups = useCallback(
    async (groupIds) => {
      const entityID = Number(idolFavoriteModalItem?.id)
      const type = favoriteModalEntityType
      if (!Number.isFinite(entityID) || entityID <= 0) return
      setIdolFavoriteModalSaving(true)
      setIdolFavoriteModalError('')
      try {
        await useStore.getState().saveFavoriteGroups(type, entityID, groupIds)
        setIdolFavoriteModalOpen(false)
        setIdolFavoriteModalItem(null)
        setFavoriteModalEntityType('idol')
        setIdolFavoriteSelectedIds([])
      } catch (err) {
        setIdolFavoriteModalError(getErrorMessage(err))
      } finally {
        setIdolFavoriteModalSaving(false)
      }
    },
    [favoriteModalEntityType, idolFavoriteModalItem]
  )

  const handleSaveIdolFavoriteGroups = handleSaveFavoriteGroups

  const handleReorderIdolFavoriteGroups = useCallback(
    async (groupIds) => {
      const type = favoriteManageEntityType || 'idol'
      await useStore.getState().reorderFavoriteGroups(type, groupIds)
    },
    [favoriteManageEntityType]
  )

  const handleRenameIdolFavoriteGroup = useCallback(
    async (groupId, name) => {
      const type = favoriteManageEntityType || 'idol'
      await useStore.getState().renameFavoriteGroup(type, groupId, name)
    },
    [favoriteManageEntityType]
  )

  const handleDeleteIdolFavoriteGroup = useCallback(
    async (groupId) => {
      const type = favoriteManageEntityType || 'idol'
      await useStore.getState().deleteFavoriteGroup(type, groupId)
    },
    [favoriteManageEntityType]
  )

  const handleLoadIdolFavoriteGroupIdols = useCallback(
    (groupId) => {
      const type = favoriteManageEntityType || 'idol'
      return fetchJavFavoriteGroupItems(type, groupId)
    },
    [favoriteManageEntityType]
  )

  const handleReorderIdolFavoriteGroupIdols = useCallback(
    async (groupId, idolIds) => {
      const type = favoriteManageEntityType || 'idol'
      await useStore.getState().reorderFavoriteItems(type, groupId, idolIds)
    },
    [favoriteManageEntityType]
  )

  const handleRemoveIdolFavoriteGroupIdols = useCallback(
    async (groupId, idolIds) => {
      const type = favoriteManageEntityType || 'idol'
      await useStore.getState().removeFavoriteItems(type, groupId, idolIds)
    },
    [favoriteManageEntityType]
  )

  const activeFavoriteEntityType =
    javTab === 'studio'
      ? 'studio'
      : javTab === 'series'
        ? 'series'
        : javTab === 'idol'
          ? 'idol'
          : 'jav'

  const activeFavoriteGroups = favoriteGroupsByType?.[activeFavoriteEntityType] || []

  const activeFavoriteGroupsLoading = Boolean(
    favoriteGroupsLoadingByType?.[activeFavoriteEntityType]
  )

  const activeFavoriteGroupsError = favoriteGroupsErrorByType?.[activeFavoriteEntityType] || null

  const activeSelectedFavoriteGroupId = activeFavoriteGroupId(activeFavoriteEntityType)
  return {
    idolFavoriteModalOpen,
    idolFavoriteModalItem,
    favoriteModalEntityType,
    idolFavoriteSelectedIds,
    idolFavoriteModalLoading,
    idolFavoriteModalSaving,
    idolFavoriteModalError,
    idolFavoriteManageOpen,
    setIdolFavoriteManageOpen,
    idolFavoriteManageEditGroupId,
    setIdolFavoriteManageEditGroupId,
    favoriteManageEntityType,
    setFavoriteManageEntityType,
    handleOpenFavoriteModal,
    handleOpenIdolFavoriteModal,
    handleCloseIdolFavoriteModal,
    activeFavoriteGroupId,
    handleFavoriteGroupSelect,
    handleCreateFavoriteGroup,
    handleSaveIdolFavoriteGroups,
    handleReorderIdolFavoriteGroups,
    handleRenameIdolFavoriteGroup,
    handleDeleteIdolFavoriteGroup,
    handleLoadIdolFavoriteGroupIdols,
    handleReorderIdolFavoriteGroupIdols,
    handleRemoveIdolFavoriteGroupIdols,
    activeFavoriteEntityType,
    activeFavoriteGroups,
    activeFavoriteGroupsLoading,
    activeFavoriteGroupsError,
    activeSelectedFavoriteGroupId,
  }
}
