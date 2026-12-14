import { zh } from '@/utils/i18n'

export function getJavPreferredTitle(item, translateTitle = false) {
  const original = item?.title?.trim()
  const chinese = item?.zh_title?.trim()
  return (translateTitle ? chinese || original : original || chinese) || ''
}

export function getJavDisplayTitle(item, translateTitle = false) {
  const code = item?.code?.trim()
  const title = getJavPreferredTitle(item, translateTitle)
  return title || code || zh('未知标题', 'Untitled')
}
