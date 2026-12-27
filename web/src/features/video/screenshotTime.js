export function screenshotTime(name) {
  const stem = String(name || '')
    .replace(/\.[^.]+$/, '')
    .replace(/^mpv_/, '')
  const match = stem.match(/^(\d{2,6})-([0-5]\d)-([0-5]\d)(\.\d+)?$/)
  if (!match) return { label: stem || name, second: null }
  const [, hours, minutes, seconds, fraction] = match
  return {
    label: [hours, minutes, seconds].join(':'),
    second: Number(hours) * 3600 + Number(minutes) * 60 + Number(seconds) + Number(fraction || 0),
  }
}
