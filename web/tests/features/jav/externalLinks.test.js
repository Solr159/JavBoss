import assert from 'node:assert/strict'
import test from 'node:test'
import {
  buildExternalLinks,
  expandLinkTemplate,
  normalizeMirror,
  removeExternalSite,
  parseExternalLinks,
} from '../../../src/features/jav/externalLinks.js'

test('default links preserve the existing destinations and unknown status uses non-uncensored sites', () => {
  for (const is_uncensored of [false, undefined, null]) {
    const links = buildExternalLinks(undefined, { code: ' ABC-123 ', is_uncensored })
    assert.deepEqual(
      links.map(({ href }) => href),
      [
        'https://www.javlibrary.com/cn/vl_searchbyid.php?keyword=ABC-123',
        'https://www.javbus.com/ABC-123',
        'https://javdb.com/search?q=ABC-123&f=all',
        'https://javmenu.com/ABC-123',
        'https://missav.ws/ABC-123',
      ]
    )
  }
  assert.deepEqual(
    buildExternalLinks('', { code: 'FC2-123', is_uncensored: true }).map(({ key }) => key),
    ['javbus', 'javdb', 'avsox']
  )
  assert.equal(
    buildExternalLinks('', { code: 'FC2-123', is_uncensored: true })[2].href,
    '/jav/avsox-redirect?code=FC2-123'
  )
  assert.deepEqual(buildExternalLinks('', { code: ' ' }), [])
})

test('both categories resolve shared definitions, preserve reference order and allow empty selections', () => {
  const config = parseExternalLinks('')
  config.sites.find((site) => site.id === 'javbus').mirror = 'http://mirror.test:8080/'
  config.sites.find((site) => site.id === 'javdb').mirror = 'https://db.test'
  config.sites.push({
    id: 'one',
    name: 'Custom',
    template: 'https://custom.test/{code}?q={code}',
    icon: '',
  })
  config.groups.censored = ['one', 'javbus', 'javdb']
  config.groups.uncensored = ['javbus', 'one']
  const code = 'A/B &中文#'
  const links = buildExternalLinks(JSON.stringify(config), { code })
  assert.deepEqual(
    links.map((site) => site.key),
    ['one', 'javbus', 'javdb']
  )
  assert.equal(links[1].href, `http://mirror.test:8080/${encodeURIComponent(code)}`)
  assert.equal(links[2].href, `https://db.test/search?q=${encodeURIComponent(code)}&f=all`)
  assert.equal(links[2].assisted, false)
  assert.equal(
    links[0].href,
    `https://custom.test/${encodeURIComponent(code)}?q=${encodeURIComponent(code)}`
  )
  assert.equal(links[0].icon, '/ico/external-link.svg')
  const uncensored = buildExternalLinks(config, { code, is_uncensored: true })
  assert.equal(uncensored[0].href, links[1].href)
  assert.equal(uncensored[1].href, links[0].href)
  config.groups.uncensored = []
  assert.deepEqual(buildExternalLinks(config, { code, is_uncensored: true }), [])
  const removed = removeExternalSite(config, 'one')
  assert.deepEqual(removed.groups.censored, ['javbus', 'javdb'])
  assert.ok(!removed.sites.some((site) => site.id === 'one'))
  assert.equal(config.groups.censored[0], 'one', 'deletion must not mutate the saved config')
})

test('older category settings retain conflicting mirrors and deduplicate identical custom sites', () => {
  const custom = { id: 'example', name: 'Shared', template: 'https://example.com/{code}', icon: '' }
  const old = {
    version: 1,
    censored: { mirrors: { javbus: 'https://first.test/' }, custom: [custom] },
    uncensored: { mirrors: { javbus: 'https://second.test' }, custom: [custom] },
  }
  const config = parseExternalLinks(JSON.stringify(old))
  assert.equal(config.version, 2)
  assert.equal(config.sites.filter((site) => !site.builtin).length, 1)
  const censored = buildExternalLinks(config, { code: 'ABC-123' })
  const uncensored = buildExternalLinks(config, { code: 'ABC-123', is_uncensored: true })
  assert.equal(censored.find((site) => site.name === 'JavBus').href, 'https://first.test/ABC-123')
  assert.equal(
    uncensored.find((site) => site.name === 'JavBus').href,
    'https://second.test/ABC-123'
  )
  assert.equal(censored.at(-1).key, uncensored.at(-1).key)
  assert.equal(
    config.groups.censored.find((id) => id.startsWith('javdb')),
    config.groups.uncensored.find((id) => id.startsWith('javdb'))
  )
})

test('unsafe origins, malformed templates and unsupported placeholders are rejected', () => {
  for (const origin of [
    'javascript:alert(1)',
    '//example.com',
    'https://user@example.com',
    'https://example.com/path',
    'https://example.com?',
    'https://example.com#',
    'https://example.com\\evil',
  ]) {
    assert.throws(() => normalizeMirror(origin), origin)
  }
  assert.equal(normalizeMirror(' http://192.168.1.2:8080/ '), 'http://192.168.1.2:8080')
  for (const template of [
    'javascript:alert("{code}")',
    'https://{code}.example.com/',
    'https://example.com/no-placeholder',
    'https://example.com/{title}',
    'https://example.com/{{code}}',
    'https://user@example.com/{code}',
    'https://example.com/has space/{code}',
  ]) {
    assert.equal(expandLinkTemplate(template, 'ABC-123'), '', template)
  }
  assert.equal(buildExternalLinks('{bad-json', { code: 'ABC-123' }).length, 5)
})

test('an AVSOX mirror opens its search page without depending on the default provider', () => {
  const config = parseExternalLinks('')
  config.sites.find((site) => site.id === 'avsox').mirror = 'https://avsox.example/'
  const link = buildExternalLinks(config, { code: 'FC2/123', is_uncensored: true }).find(
    (site) => site.key === 'avsox'
  )
  assert.equal(link.href, 'https://avsox.example/cn/search/FC2%2F123')
})
