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
  'form-field w-full rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-sm dark:border-ui-border dark:bg-ui-surface'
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
      <h3 id={`${id}-title`} className="text-base font-semibold">
        {zh('外链跳转', 'External links')}
      </h3>
      <fieldset disabled={busy} className="min-w-0 space-y-6">
        <legend className="sr-only">{zh('外链配置', 'External link settings')}</legend>
        <section aria-labelledby={`${id}-catalog`} className="space-y-3">
          <div className="flex items-center justify-between gap-3">
            <h4 id={`${id}-catalog`} className="text-sm font-semibold">
              {zh('网站配置', 'Website catalog')}
            </h4>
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
          <p id={`${id}-site-help`} className="text-xs leading-5 text-slate-500 dark:text-ui-faint">
            {zh(
              '内置站点仅修改镜像地址，留空使用默认地址。新增站点填写完整链接模板，用 {code} 表示番号，例如 https://example.com/search?q={code}。修改网站配置会同时应用到引用它的分类。',
              'Built-in sites only allow mirror origins; leave blank for defaults. Custom sites use a full link template with {code}, e.g. https://example.com/search?q={code}. Changes apply to every category referencing that site.'
            )}
          </p>
          <div
            role="region"
            aria-labelledby={`${id}-catalog`}
            tabIndex={0}
            className="max-w-full overflow-x-auto rounded-lg border border-slate-200 dark:border-ui-border"
          >
            <table className="w-full min-w-[640px] border-collapse text-sm">
              <thead className="bg-slate-50 text-left text-xs text-slate-500 dark:bg-ui-muted dark:text-ui-faint">
                <tr>
                  <th scope="col" className="w-14 px-3 py-2">
                    {zh('图标', 'Icon')}
                  </th>
                  <th scope="col" className="w-36 px-2 py-2">
                    {zh('站点名称', 'Site name')}
                  </th>
                  <th scope="col" className="px-2 py-2">
                    {zh('镜像地址 / 链接模板', 'Mirror origin / link template')}
                  </th>
                  <th scope="col" className="w-28 px-2 py-2">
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
                      className="border-t border-slate-200 dark:border-ui-border"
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
                            onChange={(event) => changeSite(site.id, { name: event.target.value })}
                          />
                        )}
                      </th>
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
                              onClick={() => change((entry) => removeExternalSite(entry, site.id))}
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
          <p id={`${id}-icon-help`} className="text-xs leading-5 text-slate-500 dark:text-ui-faint">
            {zh(
              '点击新增站点的图标上传图片，支持 PNG、JPEG、GIF、WebP、ICO，单张 ≤64 KB。最多新增 20 个站点。AVSOX 自定义镜像打开搜索页。',
              'Click a custom site icon to upload PNG, JPEG, GIF, WebP or ICO, up to 64 KB. Up to 20 custom sites. AVSOX custom mirrors open the search page.'
            )}
          </p>
        </section>
        <section
          aria-labelledby={`${id}-references`}
          className="space-y-3 border-t border-slate-200 pt-5 dark:border-ui-border"
        >
          <h4 id={`${id}-references`} className="text-sm font-semibold">
            {zh('分类引用', 'Category references')}
          </h4>
          <p className="text-xs text-slate-500 dark:text-ui-faint">
            {zh(
              '分别选择作品卡片和详情页显示的站点；未选择则不显示外链。未标记是否无码的作品使用非无码配置。',
              'Choose which sites appear on cards and detail pages. No selection hides all external links. Titles with unknown censor status use Other titles.'
            )}
          </p>
          <div className="grid gap-3 lg:grid-cols-2">
            {EXTERNAL_LINK_GROUPS.map((group) => (
              <fieldset
                key={group}
                data-link-group={group}
                className="min-w-0 rounded-lg border border-slate-200 px-3 pb-3 dark:border-ui-border"
              >
                <legend className="px-1 text-sm font-medium">{groupLabel(group)}</legend>
                <div className="flex flex-wrap gap-x-4 gap-y-3 py-3">
                  {value.sites.map((site) => {
                    const details = externalSiteDetails(site)
                    return (
                      <label
                        key={site.id}
                        className="flex min-w-0 cursor-pointer items-center gap-1.5 text-sm"
                        title={site.mirror || site.template}
                      >
                        <input
                          type="checkbox"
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
                        <span className="break-all">
                          {details.name || zh('新站点', 'New site')}
                        </span>
                      </label>
                    )
                  })}
                </div>
                <button
                  type="button"
                  className="text-xs text-blue-600 hover:underline dark:text-blue-300"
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
        </section>
        <div className="flex flex-wrap gap-3">
          <button
            type="submit"
            className="rounded-lg bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50"
          >
            {busy ? zh('处理中…', 'Working…') : zh('保存配置', 'Save settings')}
          </button>
          <button
            type="button"
            className={buttonClass}
            onClick={() => change(defaultExternalLinks)}
          >
            {zh('恢复全部默认', 'Restore all defaults')}
          </button>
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
