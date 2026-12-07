/* Allow keyboard focus on the named, horizontally scrollable table region. */
/* eslint jsx-a11y/no-noninteractive-tabindex: ["error", { "roles": ["region"] }] */
import { useEffect, useId, useRef, useState } from 'react'
import {
  EXTERNAL_LINK_GROUPS,
  MAX_CUSTOM_SITES,
  MAX_LINK_CONFIG_BYTES,
  defaultExternalLinks,
  defaultSiteReferences,
  externalSiteDetails,
  expandLinkTemplate,
  normalizeMirror,
  parseExternalLinks,
  readSiteIcon,
  removeExternalSite,
} from '@/features/jav/externalLinks'
import { saveExternalLinkSettings } from '@/features/settings/actions'
import { useStore } from '@/store'
import { getErrorMessage } from '@/utils/errors'
import { zh } from '@/utils/i18n'

const inputClass =
  'form-field w-full rounded-lg border border-slate-200 bg-white px-2.5 py-2 text-sm dark:border-ui-border dark:bg-ui-surface'
const buttonClass =
  'rounded-lg border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100 disabled:opacity-50 dark:border-ui-border dark:hover:bg-ui-hover'
const groupLabel = (group) =>
  group === 'uncensored' ? zh('无码', 'Uncensored') : zh('非无码', 'Other titles')

export default function ExternalLinkSettings() {
  const id = useId()
  const raw = useStore((state) => state.config?.jav_external_links)
  const [draft, setDraft] = useState(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')
  const errorRef = useRef(null)
  const value = draft || parseExternalLinks(raw)

  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])

  const change = (transform) => {
    setDraft((previous) => transform(previous || parseExternalLinks(raw)))
    setError('')
    setSuccess('')
  }
  const changeSite = (siteID, patch) =>
    change((entry) => ({
      ...entry,
      sites: entry.sites.map((site) => (site.id === siteID ? { ...site, ...patch } : site)),
    }))

  const upload = async (event, siteID) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setBusy(true)
    setError('')
    setSuccess('')
    try {
      changeSite(siteID, { icon: await readSiteIcon(file) })
    } catch {
      setError(
        zh(
          '请上传不超过 64 KB 的 PNG、JPEG、GIF、WebP 或 ICO 图标。',
          'Upload a PNG, JPEG, GIF, WebP or ICO icon no larger than 64 KB.'
        )
      )
    } finally {
      setBusy(false)
    }
  }

  const save = async (event) => {
    event.preventDefault()
    setError('')
    setSuccess('')
    const clean = parseExternalLinks(value)
    for (const site of clean.sites) {
      if (site.builtin) {
        try {
          site.mirror = normalizeMirror(site.mirror)
        } catch {
          setError(
            zh(
              `${externalSiteDetails(site).name}：请填写 http(s)://域名，可带端口，不含路径、查询参数或片段。`,
              `${externalSiteDetails(site).name}: enter an HTTP(S) origin with an optional port, without a path, query or fragment.`
            )
          )
          return
        }
      } else {
        site.name = site.name.trim()
        site.template = site.template.trim()
        if (!site.name || !expandLinkTemplate(site.template, 'ABC-123')) {
          setError(
            zh(
              '请填写站点名称，以及路径或参数中包含 {code} 的完整 HTTP(S) 链接模板。',
              'Enter a site name and a complete HTTP(S) template containing {code} in its path or parameters.'
            )
          )
          return
        }
      }
    }
    if (new TextEncoder().encode(JSON.stringify(clean)).length > MAX_LINK_CONFIG_BYTES) {
      setError(
        zh(
          '外链配置总大小不能超过 512 KB，请缩小图标后重试。',
          'External link settings must fit within 512 KB. Use smaller icons.'
        )
      )
      return
    }
    setBusy(true)
    try {
      await saveExternalLinkSettings(clean)
      setDraft(null)
      setSuccess(zh('外链配置已保存', 'External links saved'))
    } catch (err) {
      setError(getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form
      onSubmit={save}
      aria-labelledby={`${id}-title`}
      className="space-y-5 text-slate-800 dark:text-ui-text"
    >
      <header className="space-y-1.5">
        <h3 id={`${id}-title`} className="text-base font-semibold">
          {zh('外链跳转', 'External links')}
        </h3>
        <p className="text-sm text-slate-500 dark:text-ui-faint">
          {zh(
            '统一维护网站，再按作品分类选择显示的外链。',
            'Manage websites once, then choose which links each title category displays.'
          )}
        </p>
      </header>
      <fieldset disabled={busy} className="min-w-0">
        <legend className="sr-only">{zh('外链配置', 'External link settings')}</legend>
        <div className="space-y-5">
          <section
            aria-labelledby={`${id}-catalog`}
            className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm dark:border-ui-border dark:bg-ui-surface"
          >
            <div className="flex items-center justify-between gap-4 p-4">
              <div className="min-w-0 space-y-1">
                <h4 id={`${id}-catalog`} className="flex items-center gap-2 text-sm font-semibold">
                  {zh('网站管理', 'Website catalog')}
                  <span className="rounded-full bg-slate-100 px-2 py-0.5 text-xs font-normal tabular-nums text-slate-500 dark:bg-ui-muted dark:text-ui-faint">
                    {value.sites.length}
                  </span>
                </h4>
                <p className="text-xs text-slate-500 dark:text-ui-faint">
                  {zh(
                    '地址与图标由下方两个分类共用。',
                    'Addresses and icons are shared by both categories below.'
                  )}
                </p>
              </div>
              <button
                type="button"
                className={buttonClass}
                disabled={value.sites.filter((site) => !site.builtin).length >= MAX_CUSTOM_SITES}
                onClick={() =>
                  change((entry) => ({
                    ...entry,
                    sites: [
                      ...entry.sites,
                      {
                        id: `site-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`,
                        name: '',
                        template: '',
                        icon: '',
                      },
                    ],
                  }))
                }
              >
                {zh('添加站点', 'Add site')}
              </button>
            </div>
            <div
              role="region"
              aria-labelledby={`${id}-catalog`}
              tabIndex={0}
              className="max-w-full overflow-x-auto border-y border-slate-200 dark:border-ui-border"
            >
              <table className="w-full min-w-[640px] border-collapse text-sm">
                <thead className="bg-slate-50 text-left text-xs text-slate-500 dark:bg-ui-muted dark:text-ui-faint">
                  <tr>
                    <th scope="col" className="w-14 px-3 py-2">
                      {zh('图标', 'Icon')}
                    </th>
                    <th scope="col" className="w-32 px-2 py-2.5">
                      {zh('站点名称', 'Site name')}
                    </th>
                    <th scope="col" className="w-20 px-2 py-2.5">
                      {zh('类型', 'Type')}
                    </th>
                    <th scope="col" className="px-2 py-2.5">
                      {zh('跳转地址', 'Destination')}
                    </th>
                    <th scope="col" className="w-24 px-2 py-2.5">
                      {zh('操作', 'Actions')}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {value.sites.map((site) => {
                    const details = externalSiteDetails(site)
                    const name = details.name || zh('新站点', 'New site')
                    return (
                      <tr
                        key={site.id}
                        data-site-id={site.id}
                        className="border-t border-slate-100 first:border-t-0 dark:border-ui-border"
                      >
                        <td className="px-3 py-2">
                          {site.builtin ? (
                            <img src={details.icon} alt="" className="h-6 w-6 object-contain" />
                          ) : (
                            <label
                              className="relative flex h-8 w-8 cursor-pointer items-center justify-center rounded border border-dashed border-slate-300 focus-within:ring-2 focus-within:ring-blue-500 hover:bg-slate-100 dark:border-ui-border dark:hover:bg-ui-hover"
                              title={zh('上传网站图标', 'Upload site icon')}
                            >
                              <img
                                src={details.icon}
                                alt={zh('图标预览', 'Icon preview')}
                                className="h-6 w-6 object-contain"
                              />
                              <span className="sr-only">
                                {zh(`${name}：上传图标`, `${name}: upload icon`)}
                              </span>
                              <input
                                name={`icon-${site.id}`}
                                type="file"
                                accept="image/png,image/jpeg,image/gif,image/webp,image/x-icon,image/vnd.microsoft.icon,.ico"
                                aria-describedby={`${id}-icon-help`}
                                className="sr-only"
                                onChange={(event) => upload(event, site.id)}
                              />
                            </label>
                          )}
                        </td>
                        <th scope="row" className="px-2 py-2 text-left font-normal">
                          {site.builtin ? (
                            name
                          ) : (
                            <input
                              name={`name-${site.id}`}
                              aria-label={zh('站点名称（必填）', 'Site name (required)')}
                              className={inputClass}
                              placeholder={zh('站点名称', 'Site name')}
                              required
                              maxLength={64}
                              value={site.name}
                              onChange={(event) =>
                                changeSite(site.id, { name: event.target.value })
                              }
                            />
                          )}
                        </th>
                        <td className="px-2 py-2">
                          <span
                            className={`whitespace-nowrap rounded-md px-1.5 py-1 text-[11px] ${site.builtin ? 'bg-slate-100 text-slate-500 dark:bg-ui-muted dark:text-ui-faint' : 'bg-blue-50 text-blue-700 dark:bg-blue-500/10 dark:text-blue-300'}`}
                          >
                            {site.builtin ? zh('内置', 'Built-in') : zh('自定义', 'Custom')}
                          </span>
                        </td>
                        <td className="px-2 py-2">
                          <input
                            name={`${site.builtin ? 'mirror' : 'template'}-${site.id}`}
                            type="url"
                            className={inputClass}
                            required={!site.builtin}
                            value={site.builtin ? site.mirror || '' : site.template}
                            aria-label={
                              site.builtin
                                ? zh(`${name} 镜像地址`, `${name} mirror origin`)
                                : zh(`${name} 链接模板（必填）`, `${name} link template (required)`)
                            }
                            aria-describedby={`${id}-site-help`}
                            placeholder={
                              site.builtin
                                ? details.origin || zh('自动解析', 'Resolve automatically')
                                : 'https://example.com/search?q={code}'
                            }
                            maxLength={2048}
                            autoCapitalize="none"
                            autoCorrect="off"
                            spellCheck={false}
                            onChange={(event) =>
                              changeSite(site.id, {
                                [site.builtin ? 'mirror' : 'template']: event.target.value,
                              })
                            }
                          />
                        </td>
                        <td className="whitespace-nowrap px-2 py-2">
                          <div className="flex items-center gap-2 text-xs">
                            {!site.builtin && site.icon && (
                              <button
                                type="button"
                                className="text-slate-500 hover:underline dark:text-ui-faint"
                                onClick={() => changeSite(site.id, { icon: '' })}
                              >
                                {zh('清除图标', 'Clear icon')}
                              </button>
                            )}
                            {site.id !== site.builtin && (
                              <button
                                type="button"
                                className="text-red-600 hover:underline dark:text-red-300"
                                aria-label={zh(`删除 ${name}`, `Delete ${name}`)}
                                onClick={() =>
                                  change((entry) => removeExternalSite(entry, site.id))
                                }
                              >
                                {zh('删除', 'Delete')}
                              </button>
                            )}
                          </div>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
            <details className="px-4 py-3 text-xs text-slate-500 dark:text-ui-faint">
              <summary className="cursor-pointer select-none rounded font-medium focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500">
                {zh('地址填写与图标说明', 'Address and icon help')}
              </summary>
              <div className="mt-3 space-y-2 leading-5">
                <p id={`${id}-site-help`}>
                  {zh(
                    '内置站点：填写镜像地址，留空使用默认地址。自定义站点：填写完整链接模板，用 {code} 代表番号。',
                    'Built-in sites: enter a mirror origin, or leave blank for defaults. Custom sites: enter a full link template using {code} for the title code.'
                  )}
                </p>
                <p>
                  <span>{zh('模板示例：', 'Example: ')}</span>
                  <code className="break-all rounded bg-slate-100 px-1.5 py-0.5 text-slate-700 dark:bg-ui-muted dark:text-ui-secondary">
                    https://example.com/search?q={'{code}'}
                  </code>
                </p>
                <p id={`${id}-icon-help`}>
                  {zh(
                    '点击自定义站点的图标上传图片，支持 PNG、JPEG、GIF、WebP、ICO，单张 ≤64 KB。最多新增 20 个站点。',
                    'Click a custom site icon to upload PNG, JPEG, GIF, WebP or ICO, up to 64 KB. Up to 20 custom sites.'
                  )}
                </p>
                <p>
                  {zh(
                    'AVSOX 填写镜像地址后打开镜像搜索页。',
                    'An AVSOX mirror opens its search page.'
                  )}
                </p>
              </div>
            </details>
          </section>
          <section
            aria-labelledby={`${id}-references`}
            className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm dark:border-ui-border dark:bg-ui-surface"
          >
            <div className="mb-4 space-y-1">
              <h4 id={`${id}-references`} className="text-sm font-semibold">
                {zh('分类显示', 'Category references')}
              </h4>
              <p className="text-xs text-slate-500 dark:text-ui-faint">
                {zh(
                  '勾选该分类需要显示的网站；全部取消可隐藏外链。',
                  'Select the websites to display for each category. Clear all to hide external links.'
                )}
              </p>
            </div>
            <div className="grid gap-3 lg:grid-cols-2">
              {EXTERNAL_LINK_GROUPS.map((group) => (
                <fieldset
                  key={group}
                  data-link-group={group}
                  className="min-w-0 rounded-lg bg-slate-50 p-3 dark:bg-ui-muted/50"
                >
                  <legend className="sr-only">{groupLabel(group)}</legend>
                  <div className="mb-3 flex items-center justify-between gap-2">
                    <span className="text-sm font-medium">{groupLabel(group)}</span>
                    <span className="text-xs tabular-nums text-slate-500 dark:text-ui-faint">
                      {zh(
                        `已选 ${value.groups[group].length} 个`,
                        `${value.groups[group].length} selected`
                      )}
                    </span>
                  </div>
                  <div className="grid grid-cols-2 gap-2">
                    {value.sites.map((site) => {
                      const details = externalSiteDetails(site)
                      return (
                        <label
                          key={site.id}
                          className={`flex min-w-0 cursor-pointer items-center gap-2 rounded-lg border px-2 py-2.5 text-xs transition-colors ${value.groups[group].includes(site.id) ? 'border-blue-200 bg-blue-50 text-blue-900 dark:border-blue-500/40 dark:bg-blue-500/10 dark:text-blue-200' : 'border-slate-200 bg-white text-slate-600 hover:border-slate-300 dark:border-ui-border dark:bg-ui-surface dark:text-ui-secondary'}`}
                          title={site.mirror || site.template}
                        >
                          <input
                            type="checkbox"
                            className="h-3.5 w-3.5 shrink-0 accent-blue-600"
                            name={`${group}-${site.id}`}
                            checked={value.groups[group].includes(site.id)}
                            onChange={(event) =>
                              change((entry) => ({
                                ...entry,
                                groups: {
                                  ...entry.groups,
                                  [group]: event.target.checked
                                    ? [...entry.groups[group], site.id]
                                    : entry.groups[group].filter((id) => id !== site.id),
                                },
                              }))
                            }
                          />
                          <img
                            src={details.icon}
                            alt=""
                            className="h-4 w-4 shrink-0 object-contain"
                          />
                          <span className="truncate">
                            {details.name || zh('新站点', 'New site')}
                          </span>
                        </label>
                      )
                    })}
                  </div>
                  <button
                    type="button"
                    className="mt-3 text-xs text-slate-500 hover:text-blue-600 hover:underline dark:text-ui-faint dark:hover:text-blue-300"
                    onClick={() =>
                      change((entry) => ({
                        ...entry,
                        groups: { ...entry.groups, [group]: defaultSiteReferences(group) },
                      }))
                    }
                  >
                    {zh('恢复默认引用', 'Restore default references')}
                  </button>
                </fieldset>
              ))}
            </div>
            <p className="mt-3 text-xs text-slate-500 dark:text-ui-faint">
              {zh(
                '未标记是否无码的作品使用「非无码」配置。',
                'Titles with unknown censor status use Other titles.'
              )}
            </p>
          </section>
          <footer className="flex flex-wrap items-center justify-between gap-3 border-t border-slate-200 pt-4 dark:border-ui-border">
            <button
              type="button"
              className="py-2 text-xs text-slate-500 hover:text-slate-800 hover:underline disabled:opacity-50 dark:text-ui-faint dark:hover:text-ui-text"
              onClick={() => change(defaultExternalLinks)}
            >
              {zh('恢复全部默认', 'Restore all defaults')}
            </button>
            <div className="flex flex-wrap items-center gap-2">
              {draft && (
                <span className="mr-1 text-xs text-amber-700 dark:text-amber-300">
                  {zh('有未保存的修改', 'Unsaved changes')}
                </span>
              )}
              <button
                type="button"
                className={buttonClass}
                onClick={() => {
                  setDraft(null)
                  setError('')
                  setSuccess('')
                }}
              >
                {zh('放弃修改', 'Discard changes')}
              </button>
              <button
                type="submit"
                className="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
              >
                {busy ? zh('处理中…', 'Working…') : zh('保存配置', 'Save settings')}
              </button>
            </div>
          </footer>
        </div>
      </fieldset>
      {error && (
        <p
          ref={errorRef}
          tabIndex={-1}
          role="alert"
          className="text-sm text-red-600 dark:text-red-300"
        >
          {error}
        </p>
      )}
      {success && (
        <p role="status" className="text-sm text-green-700 dark:text-green-300">
          {success}
        </p>
      )}
    </form>
  )
}
