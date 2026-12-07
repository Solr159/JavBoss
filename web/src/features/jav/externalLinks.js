export const EXTERNAL_LINK_GROUPS = ['censored', 'uncensored']
export const MAX_CUSTOM_SITES = 20
export const MAX_ICON_BYTES = 256 * 1024
export const MAX_LINK_CONFIG_BYTES = 512 * 1024
export const DEFAULT_SITE_ICON = '/ico/external-link.svg'

const sites = {
  javlibrary: {
    name: 'JavLibrary',
    origin: 'https://www.javlibrary.com',
    path: '/cn/vl_searchbyid.php?keyword={code}',
    icon: '/ico/javlibrary.ico',
  },
  javbus: {
    name: 'JavBus',
    origin: 'https://www.javbus.com',
    path: '/{code}',
    icon: '/ico/javbus.ico',
  },
  javdb: {
    name: 'JavDB',
    origin: 'https://javdb.com',
    path: '/search?q={code}&f=all',
    icon: '/ico/javdb.png',
  },
  javmenu: {
    name: 'JavMenu',
    origin: 'https://javmenu.com',
    path: '/{code}',
    icon: '/ico/javmenu.png',
  },
  missav: { name: 'MissAV', origin: 'https://missav.ws', path: '/{code}', icon: '/ico/missav.ico' },
  avsox: { name: 'AVSOX', origin: 'https://avsox.shop', path: '', icon: '/ico/avsox.ico' },
}

export function defaultSiteReferences(group) {
  return group === 'uncensored'
    ? ['javbus', 'javdb', 'avsox']
    : ['javlibrary', 'javbus', 'javdb', 'javmenu', 'missav']
}

export function externalSiteDetails(site) {
  const builtin = sites[site.builtin]
  return {
    ...site,
    ...(builtin || {}),
    key: site.id,
    icon: builtin?.icon || site.icon || DEFAULT_SITE_ICON,
  }
}

export function defaultExternalLinks() {
  return {
    version: 2,
    sites: Object.keys(sites).map((id) => ({ id, builtin: id, mirror: '' })),
    groups: Object.fromEntries(
      EXTERNAL_LINK_GROUPS.map((group) => [group, defaultSiteReferences(group)])
    ),
  }
}

export function parseExternalLinks(raw) {
  let value = raw
  try {
    if (typeof raw === 'string') value = JSON.parse(raw)
  } catch {
    value = null
  }
  const config = defaultExternalLinks()
  if (value?.version === 2 && Array.isArray(value.sites)) {
    return {
      version: 2,
      sites: value.sites.map((site) => ({ ...site })),
      groups: Object.fromEntries(
        EXTERNAL_LINK_GROUPS.map((group) => [
          group,
          Array.isArray(value.groups?.[group])
            ? [...value.groups[group]]
            : defaultSiteReferences(group),
        ])
      ),
    }
  }
  if (value?.version !== 1) return config

  // Preserve earlier category-specific mirrors as separate catalog entries only
  // when they differ. Identical definitions become shared references.
  const assigned = new Set()
  for (const group of EXTERNAL_LINK_GROUPS) {
    config.groups[group] = defaultSiteReferences(group).map((key) => {
      const mirror = String(value[group]?.mirrors?.[key] || '')
        .trim()
        .replace(/\/$/, '')
      const site = config.sites.find((site) => site.id === key)
      if (!assigned.has(key)) {
        site.mirror = mirror
        assigned.add(key)
      } else if (site.mirror !== mirror) {
        const id = `${key}-${group}`
        config.sites.push({ id, builtin: key, mirror })
        return id
      }
      return key
    })
    for (const old of Array.isArray(value[group]?.custom) ? value[group].custom : []) {
      let site = config.sites.find(
        (site) =>
          !site.builtin &&
          site.name === old.name &&
          site.template === old.template &&
          site.icon === old.icon
      )
      if (!site) {
        site = { ...old, id: `legacy-${config.sites.length}` }
        config.sites.push(site)
      }
      config.groups[group].push(site.id)
    }
  }
  return config
}

export function removeExternalSite(config, id) {
  return {
    ...config,
    sites: config.sites.filter((site) => site.id !== id),
    groups: Object.fromEntries(
      EXTERNAL_LINK_GROUPS.map((group) => [
        group,
        config.groups[group].filter((reference) => reference !== id),
      ])
    ),
  }
}

export function normalizeMirror(value) {
  const text = String(value || '').trim()
  if (!text) return ''
  const url = new URL(text)
  if (
    !/^https?:$/.test(url.protocol) ||
    !url.hostname ||
    url.username ||
    url.password ||
    (url.pathname !== '/' && url.pathname !== '') ||
    url.search ||
    url.hash ||
    /[\\\s?#{}]/.test(text) ||
    !/^https?:\/\//.test(text)
  ) {
    throw new Error('Invalid mirror origin')
  }
  return url.origin
}

export function expandLinkTemplate(template, code) {
  const text = String(template || '').trim()
  if (
    !text.includes('{code}') ||
    /[{}]/.test(text.replaceAll('{code}', '')) ||
    /[\\\s]/.test(text) ||
    !/^https?:\/\//.test(text)
  )
    return ''
  try {
    // Keep the destination fixed; placeholders belong in the path/query/fragment.
    const check = new URL(text)
    if (
      !/^https?:$/.test(check.protocol) ||
      !check.hostname ||
      check.username ||
      check.password ||
      /[{}]/.test(check.host)
    )
      return ''
    return text.replaceAll('{code}', encodeURIComponent(String(code || '').trim()))
  } catch {
    return ''
  }
}

let cachedRaw
let cachedConfig

export function buildExternalLinks(raw, item) {
  const code = String(item?.code || '').trim()
  if (!code) return []
  const group = item?.is_uncensored === true ? 'uncensored' : 'censored'
  // Icons live in this JSON value. Parse it once across all cards, rather than
  // decoding the same uploaded images again for every card and hover update.
  if (!cachedConfig || cachedRaw !== raw || typeof raw === 'object') {
    cachedRaw = raw
    cachedConfig = parseExternalLinks(raw)
  }
  const catalog = new Map(cachedConfig.sites.map((site) => [site.id, site]))
  return cachedConfig.groups[group].flatMap((id) => {
    const entry = catalog.get(id)
    if (!entry) return []
    const site = externalSiteDetails(entry)
    if (!site.builtin) {
      const href = expandLinkTemplate(site.template, code)
      return href ? [{ ...site, href }] : []
    }
    if (!sites[site.builtin]) return []
    let mirror = ''
    try {
      mirror = normalizeMirror(site.mirror)
    } catch {
      /* Use the default. */
    }
    return [
      {
        ...site,
        href:
          site.builtin === 'avsox'
            ? mirror
              ? expandLinkTemplate(`${mirror}/cn/search/{code}`, code)
              : `/jav/avsox-redirect?code=${encodeURIComponent(code)}`
            : expandLinkTemplate(`${mirror || site.origin}${site.path}`, code),
        // Explicit mirrors must not be replaced by the extension's own mirror selection.
        assisted: site.builtin === 'javdb' && !mirror,
      },
    ]
  })
}

export async function readSiteIcon(file) {
  const type = file?.type || (/\.svg$/i.test(file?.name || '') ? 'image/svg+xml' : '')
  if (
    !file ||
    !file.size ||
    file.size > MAX_ICON_BYTES ||
    !/^image\/(png|jpeg|gif|webp|x-icon|vnd.microsoft.icon|svg\+xml)$/.test(type)
  ) {
    throw new Error('icon-format')
  }
  if (type === 'image/svg+xml') {
    const document = new DOMParser().parseFromString(await file.text(), type)
    if (
      document.querySelector('parsererror') ||
      document.documentElement.localName !== 'svg' ||
      document.documentElement.namespaceURI !== 'http://www.w3.org/2000/svg'
    ) {
      throw new Error('icon-format')
    }
  }
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onerror = () => reject(new Error('icon-read'))
    reader.onload = () => resolve(reader.result)
    // Keep SVG in an image context; never insert uploaded markup into the page.
    reader.readAsDataURL(file.type ? file : file.slice(0, file.size, type))
  })
}
