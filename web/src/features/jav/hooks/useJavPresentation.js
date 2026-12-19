import { useStore } from '@/store'
import { configFlag } from '@/utils/config'

export default function useJavPresentation() {
  const portrait = useStore((state) => configFlag(state.config?.jav_card_portrait, true))
  const highSaturationTags = useStore((state) =>
    configFlag(state.config?.jav_high_saturation_tags, true)
  )
  const preferChineseName = useStore((state) =>
    configFlag(state.config?.jav_idol_prefer_chinese_name)
  )
  const hideStudio = useStore((state) => configFlag(state.config?.jav_hide_studio))
  const hideSeries = useStore((state) => configFlag(state.config?.jav_hide_series))
  const hideIdols = useStore((state) => configFlag(state.config?.jav_hide_idols))
  const hideTags = useStore((state) => configFlag(state.config?.jav_hide_tags))
  const showFullFavoriteRating = useStore((state) =>
    configFlag(state.config?.jav_favorite_rating_show_full, false)
  )
  const showSimplifiedTags = useStore((state) => configFlag(state.config?.jav_tag_show_simplified))
  return {
    portrait,
    highSaturationTags,
    preferChineseName,
    hideStudio,
    hideSeries,
    hideIdols,
    hideTags,
    showFullFavoriteRating,
    showSimplifiedTags,
  }
}
