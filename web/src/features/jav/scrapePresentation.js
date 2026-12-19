import { zh } from '@/utils/i18n'
import { providerNames } from '@/features/jav/providerNames'

export const scrapeQueueLabels = {
  pending_scrape: ['等待刮削', 'Awaiting scrape'],
  pending_cover: ['等待封面下载', 'Awaiting cover download'],
  pending_enrichment: ['等待补全', 'Awaiting enrichment'],
}
export const activeScrapeStatuses = ['running', ...Object.keys(scrapeQueueLabels)]

const steps = {
  check: ['检查刮削条件', 'Check eligibility'],
  identify: ['识别番号', 'Identify movie code'],
  local: ['查找本地影片', 'Search library'],
  metadata: ['获取影片信息', 'Look up movie'],
  save: ['保存影片信息', 'Save movie'],
  link_mismatch: ['检查已有关联', 'Check existing link'],
  replace_link: ['更新影片关联', 'Update movie link'],
  clear_link: ['解除影片关联', 'Remove movie link'],
  existing_link: ['沿用已有关联', 'Reuse existing link'],
  link: ['关联视频文件', 'Link video file'],
  studio: ['补全片商', 'Find studio'],
  series: ['补全系列', 'Find series'],
  series_studio: ['设置系列所属片商', 'Set series studio'],
  idols: ['补全演员列表', 'Find cast'],
  cover: ['下载封面', 'Download cover'],
}

export const stepTitle = (name) =>
  Object.hasOwn(steps, name) ? zh(...steps[name]) : zh('其他步骤', 'Other step')

export function elapsed(ms) {
  if (!Number.isFinite(ms)) return '—'
  if (ms < 1) return zh('不足 1 毫秒', '<1 ms')
  if (ms < 1000) return zh(ms + ' 毫秒', ms + ' ms')
  const seconds = Number((ms / 1000).toFixed(2))
  if (seconds < 60) return zh(seconds + ' 秒', seconds + ' s')
  const m = Math.floor(seconds / 60),
    s = Math.floor(seconds % 60)
  return zh(m + ' 分 ' + s + ' 秒', m + ' min ' + s + ' s')
}

export function readAttempts(values) {
  return Array.isArray(values)
    ? values
        .filter((a) => typeof a?.provider === 'string')
        .map((a) => ({
          ...a,
          provider: Object.hasOwn(providerNames, a.provider)
            ? providerNames[a.provider]
            : a.provider,
        }))
    : []
}

export function failureMessage(error = '', fallback) {
  if (/video location missing or replaced/i.test(error))
    return zh(
      '文件已移除或被替换，请重新扫描目录。',
      'The file was removed or replaced. Scan the directory again.'
    )
  if (/changed (during|since)/i.test(error))
    return zh(
      '文件、番号或关联信息已更改。请确认当前设置后重新扫描。',
      'The file, movie or link changed. Check the current settings and rescan.'
    )
  if (/database is locked|database is busy/i.test(error))
    return zh('数据库正忙，请稍后重试。', 'The database is busy. Try again shortly.')
  if (/no space left|disk is full/i.test(error))
    return zh('磁盘空间不足，请清理空间后重试。', 'Free some disk space and try again.')
  if (/permission denied|read-only file system/i.test(error))
    return zh('没有文件访问权限，请检查目录权限。', 'Check the file and directory permissions.')
  if (/timeout|timed out|deadline exceeded/i.test(error))
    return zh('等待响应超时，请稍后重试。', 'The request timed out. Try again later.')
  if (/(?:http|status|response)\D{0,12}429\b|too many requests/i.test(error))
    return zh(
      '数据源限制了请求频率，请稍后重试。',
      'The source is limiting requests. Try again later.'
    )
  if (/(?:http|status|response)\D{0,12}(401|403)\b|forbidden/i.test(error))
    return zh(
      '数据源拒绝访问，请检查站点的访问要求。',
      'Access was denied. Check the site’s access requirements.'
    )
  if (
    /no such host|dial tcp|connection refused|connection reset|network is unreachable|proxyconnect/i.test(
      error
    )
  )
    return zh(
      '无法连接数据源，请检查网络和代理设置。',
      'Could not reach the source. Check your network and proxy settings.'
    )
  return (
    fallback ??
    zh(
      '未能完成操作。可展开查看错误详情，或稍后重试。',
      'The operation failed. Review the error details or try again later.'
    )
  )
}

export function describeStep(step, attempts = readAttempts(step.attempts)) {
  const { name, status, data, error } = step
  if (status === 'failed') {
    if (name === 'metadata') {
      const failed = attempts.filter((attempt) => attempt.status === 'failed')
      if (failed.length) {
        const sources = [...new Set(failed.map((attempt) => attempt.provider))].join(zh('、', ', '))
        const misses = attempts.filter((attempt) => attempt.status === 'not_found').length
        const summary = zh(`${sources} 查询失败。`, `Lookup failed on ${sources}. `)
        const fallback =
          misses && misses + failed.length === attempts.length
            ? zh('其余查询均未匹配。', 'No other lookup found a match.')
            : zh('请稍后重试。', 'Try again later.')
        return summary + failureMessage(error, fallback)
      }
    }
    return error
      ? failureMessage(error)
      : zh('此步骤未完成，请稍后重试。', 'This step failed. Try again later.')
  }
  if (status === 'canceled') return zh('此步骤已停止。', 'This step was canceled.')
  if (status === 'pending') return zh('等待执行。', 'Waiting to start.')
  if (status === 'running') {
    switch (name) {
      case 'existing_link':
        return zh('正在确认此视频之前的关联。', 'Checking the existing movie link…')
      case 'clear_link':
        return zh('正在解除此视频与原影片的关联。', 'Removing the previous movie link…')
      case 'replace_link':
        return zh('正在将此视频关联到新匹配的影片。', 'Updating the movie link…')
      case 'link':
        return zh('正在把文件与影片库中的记录关联。', 'Linking this file to the library record…')
      case 'metadata':
        return zh(
          '正在按番号查找影片标题和发行信息。',
          'Looking up the title and release information by code…'
        )
      case 'cover':
        return zh('正在查找并保存可用的封面图片。', 'Looking for a usable cover and saving it…')
      case 'series_studio':
        return zh('正在检查系列是否缺少片商信息。', 'Checking whether the series has a studio.')
      case 'studio':
      case 'idols':
      case 'series':
        return zh('正在按番号和发行日期核对影片。', 'Checking the movie code and release date…')
      default:
        return zh('正在处理，请稍候。', 'Working…')
    }
  }
  if (status === 'skipped') {
    switch (step.skip_reason) {
      case 'override':
        return zh('此视频已设置为跳过刮削。', 'Scraping is turned off for this video.')
      case 'short':
        return zh(
          '视频不足 15 分钟，已跳过自动刮削。',
          'This video is shorter than 15 minutes and was skipped automatically.'
        )
      case 'series_has_studio':
        return zh('该系列已有所属片商，无需补全。', 'The series already has a studio.')
      case 'confirmed_no_series':
        return zh('已标记为无系列，跳过系列查询。', 'Marked as standalone. Series lookup skipped.')
      case 'no_series':
        return zh('影片未关联系列，无需补全。', 'This movie has no linked series.')
      case 'no_studio':
        return zh(
          '影片缺少片商信息，暂时无法补全。',
          'The movie has no studio to assign to its series.'
        )
      case 'exists':
        return name === 'cover'
          ? zh('本地已有可用封面，无需重复下载。', 'A valid cover is already available.')
          : zh('影片已有这项信息，已保留原有内容。', 'Existing information was kept.')
      case 'undated':
        return zh(
          '缺少发行日期，暂时无法核对是否为同一部影片。',
          'A release date is needed to verify the movie match.'
        )
      case 'disabled':
        return zh('未启用封面下载。', 'Cover downloads are disabled.')
      default:
        return zh('本次无需执行。', 'This step was not needed.')
    }
  }
  if (status === 'not_found') {
    switch (name) {
      case 'identify':
        return zh(
          '无法从文件名识别番号。请检查文件名或手动指定番号。',
          'No code was detected. Check the filename or set a code manually.'
        )
      case 'local':
        return zh(
          '本地没有匹配的影片，需要向数据源查询。',
          'No library match. An external lookup is needed.'
        )
      case 'metadata':
        return zh(
          '没有找到匹配的影片，请检查识别出的番号。',
          'No matching movie was found. Check the detected code.'
        )
      case 'cover':
        return zh('未找到可用的封面图片。', 'No usable cover was found.')
      case 'studio':
        return zh('未找到可用的片商名称。', 'No usable studio name was found.')
      case 'series':
        return zh(
          '未找到系列名称，影片可能不属于任何系列。',
          'No series name was found. This may be a standalone movie.'
        )
      case 'idols':
        return zh('未找到可用的演员名单。', 'No cast information was found.')
      default:
        return zh('未找到相关信息。', 'No information was found.')
    }
  }
  if (status !== 'success') return zh('暂无结果。', 'No result yet.')
  if (name === 'check' && !data?.code)
    return zh('视频符合刮削条件。', 'This video is eligible for scraping.')
  if (!data) return zh('已完成。', 'Completed.')
  const { code } = data
  switch (name) {
    case 'check':
      return zh('使用手动指定的番号 ' + code, 'Using the manually specified code ' + code)
    case 'identify': {
      const codes = data.codes.join(zh('、', ', '))
      return zh('候选番号为 ' + codes, 'Possible codes include ' + codes)
    }
    case 'local':
      return zh(
        '已在本地找到 ' + code + '，沿用已有影片信息。',
        'Found ' + code + ' in the library. Existing metadata was reused.'
      )
    case 'metadata':
      return [code, data.title].filter(Boolean).join(' · ')
    case 'save':
      return zh(code + ' 的信息已保存到影片库。', code + ' is saved in the library.')
    case 'existing_link':
      return zh('此视频之前已关联 ' + code + '。', 'This video was already linked to ' + code + '.')
    case 'link_mismatch':
      return zh(
        '原关联番号 ' + code + ' 与本次识别的番号不匹配，需重新查找影片。',
        'The previous code ' + code + ' no longer matches. A new lookup is needed.'
      )
    case 'replace_link': {
      const change = data.previous_code + ' → ' + code
      return zh('此视频的关联已更新（' + change + '）。', 'Movie link updated (' + change + ').')
    }
    case 'clear_link':
      return zh(
        '已解除此视频与 ' + code + ' 的关联。',
        'This video was unlinked from ' + code + '.'
      )
    case 'link':
      return zh('此文件已关联到 ' + code, 'File linked to ' + code)
    case 'studio': {
      const names = data.studios.join(' / ')
      return zh(
        '已补全片商。查询到的名称为 ' + names,
        'Studio linked. Names returned include ' + names
      )
    }
    case 'series':
      if (data.no_series) return zh('已将影片标记为无系列。', 'Movie marked as standalone.')
      return zh('已关联系列「' + data.series + '」', 'Linked to the series “' + data.series + '”')
    case 'series_studio':
      if (!data.series) return zh('已关联系列与片商。', 'Linked the series to its studio.')
      return zh(
        '已将「' + data.studio + '」设置为系列「' + data.series + '」的所属片商。',
        'Set “' + data.studio + '” as the studio for “' + data.series + '”.'
      )
    case 'idols': {
      const actors = data.actors.join(zh('、', ', '))
      return zh('已关联演员 ' + actors, 'Linked cast members include ' + actors)
    }
    case 'cover':
      return zh('已保存 ' + code + ' 的封面。', 'Cover saved for ' + code)
    default:
      return zh('已完成。', 'Completed.')
  }
}
