import { useStore } from '@/store'
import { useMemo } from 'react'

export default function useJavPreviews() {
  const details = useStore((state) => state.details)
  return useMemo(
    () => ({
      loadIdolPreview: (item) => details.load('idol', item),
      loadStudioPreview: (item) => details.load('studio', item),
      loadSeriesPreview: (item) => details.load('series', item),
    }),
    [details]
  )
}
