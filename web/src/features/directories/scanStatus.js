export const formatScanElapsedTime = (elapsedMS) => {
  const value = Number(elapsedMS)
  const seconds = Number.isFinite(value) ? Math.max(0, Math.floor(value / 1000)) : 0
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map((part) => String(part).padStart(2, '0'))
    .join(':')
}

export const directoryWorkStatus = (directory) =>
  directory?.work_status || (directory?.is_scanning ? 'scanning' : 'idle')

export const isDirectoryScanning = (directory) => {
  const status = directoryWorkStatus(directory)
  return status === 'scanning' || status === 'stopping'
}
