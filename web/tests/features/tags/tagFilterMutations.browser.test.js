import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'tag managers reconcile pinned filters across mutations, history and reload',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const mockTags = `(() => {
      const original = window.fetch;
      let videoTags = JSON.parse(sessionStorage.getItem('test-video-tags') || '[{"id":11,"name":"Old","count":1}]');
      let javTags = [{id:21, name:'JAV tag', count:1}];
      window.confirm = () => true;
      window.fetch = async (input, init = {}) => {
        const path = new URL(input, location.origin).pathname;
        if (path === '/tags/11') {
          videoTags = init.method === 'DELETE' ? [] : [{...videoTags[0], name:JSON.parse(init.body).name}];
          sessionStorage.setItem('test-video-tags', JSON.stringify(videoTags));
          window.requests = [];
          return Response.json({});
        }
        if (path === '/jav/tags/21') {
          javTags = [];
          return Response.json({});
        }
        if (path === '/tags') return Response.json(videoTags);
        if (path === '/jav/tags') return Response.json(javTags);
        return original(input, init);
      };
    })()`
    const { origin, command, evaluate, waitFor, reloadPage } = await openBrowser(t, {
      cacheDir: 'node_modules/.vite-tag-filter-mutations-test',
      plugins: [
        {
          name: 'tag-mutation-fixture',
          transform(code, id) {
            if (!id.endsWith('/tests/fixtures/app.jsx')) return
            return code.replace('createRoot(document', `;${mockTags};\ncreateRoot(document`)
          },
        },
      ],
    })
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(`document.querySelector('header button[aria-label="Tags"]')`)
    await waitFor(`window.testStore.getState().tags.some(tag => tag.id === 11)`)
    await evaluate(`window.testStore.getState().setVideoTagIds([11])`)
    await waitFor(`new URLSearchParams(location.search).get('tag_ids') === '11'`)
    await evaluate(`window.testStore.getState().toggleFilterPin('video-tag-11')`)
    await waitFor(`history.state.__javbossFilterPins?.video?.['video-tag-11']`)
    await evaluate(`window.testStore.getState().setSearchTerm('first')`)
    await waitFor(`new URLSearchParams(location.search).get('search') === 'first'`)
    await evaluate(`window.testStore.getState().setSearchTerm('anchor')`)
    await waitFor(`new URLSearchParams(location.search).get('search') === 'anchor'`)

    const stepHistory = async (delta) => {
      const index = `history.state.__javbossHistoryIndex ?? history.state.usr?.__javbossHistoryIndex`
      const before = await evaluate(index)
      await evaluate(`history.go(${delta})`)
      await waitFor(`(${index}) === ${before + delta}`)
    }

    const editTags = async (selector) => {
      await evaluate(`document.querySelector(${JSON.stringify(selector)}).click()`)
      await waitFor(`document.querySelector('.tag-management-modal-list .skeuo-tag')`)
      await evaluate(
        `[...document.querySelectorAll('[role="dialog"] button')].find(b => b.textContent === 'Edit').click()`
      )
      await waitFor(`document.querySelector('.skeuo-tag--edit-mode')`)
    }
    const closeTags = async () => {
      await evaluate(`document.querySelector('[aria-label="Close tag management"]').click()`)
      await waitFor(`!document.querySelector('[aria-label="Close tag management"]')`)
    }
    await editTags('header button[aria-label="Tags"]')
    await evaluate(`document.querySelector('.tag-management-modal-list .skeuo-tag-main').click()`)
    await waitFor(`document.querySelector('input[placeholder="Enter a new tag name"]')`)
    await evaluate(`(() => {
      const input = document.querySelector('input[placeholder="Enter a new tag name"]');
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'New');
      input.dispatchEvent(new Event('input', {bubbles:true}));
    })()`)
    await evaluate(
      `[...document.querySelectorAll('[role="dialog"] button')].find(b => b.textContent === 'Save').click()`
    )
    await waitFor(`!document.querySelector('input[placeholder="Enter a new tag name"]')`)
    await closeTags()
    const assertNewPin = async () => {
      assert.deepEqual(await evaluate('window.testStore.getState().videoTagIds'), [11])
      assert.deepEqual(await evaluate('window.testStore.getState().pinnedFilters.video'), {
        'video-tag-11': { videoTagIds: [11] },
      })
      assert.equal(
        await evaluate(
          `window.requests.some(r => new URL(r.url, location.origin).searchParams.get('tags')?.includes('Old'))`
        ),
        false
      )
    }
    await assertNewPin()
    await stepHistory(-1)
    await waitFor(`new URLSearchParams(location.search).get('search') === 'first'`)
    await assertNewPin()
    await stepHistory(1)
    await waitFor(`new URLSearchParams(location.search).get('search') === 'anchor'`)
    await reloadPage()
    await waitFor(`document.querySelector('header button[aria-label="Tags"]')`)
    // This older entry still contains Old at version 0 and was never revisited.
    await stepHistory(-2)
    await waitFor(`!new URLSearchParams(location.search).has('search')`)
    await assertNewPin()
    await stepHistory(2)
    await waitFor(`new URLSearchParams(location.search).get('search') === 'anchor'`)

    await editTags('header button[aria-label="Tags"]')
    await evaluate(
      `document.querySelector('.tag-management-modal-list button[aria-label="Delete tag"]').click()`
    )
    await waitFor(`window.testStore.getState().tags.length === 0`)
    await closeTags()
    await waitFor(`!new URLSearchParams(location.search).has('tag_ids')`)
    await stepHistory(-1)
    await waitFor(
      `!new URLSearchParams(location.search).has('tag_ids') && window.testStore.getState().videoTagIds.length === 0`
    )
    assert.deepEqual(await evaluate('window.testStore.getState().pinnedFilters.video'), {})
    await stepHistory(1)
    await waitFor(`!new URLSearchParams(location.search).has('tag_ids')`)

    await evaluate(`document.querySelector('aside button[aria-label="JAV"]').click()`)
    await waitFor(`window.testStore.getState().viewMode === 'jav'`)
    await evaluate(`window.testStore.setState({javTags:[21]})`)
    await waitFor(`new URLSearchParams(location.search).get('tag_ids') === '21'`)
    await evaluate(`window.testStore.getState().toggleFilterPin('jav-tag-21')`)
    await waitFor(`history.state.__javbossFilterPins?.['jav-list']?.['jav-tag-21']`)
    await evaluate(`window.testStore.getState().setJavSearchTerm('tag-delete')`)
    await waitFor(`new URLSearchParams(location.search).get('search') === 'tag-delete'`)
    await editTags('aside button[aria-label="Tags"]')
    await evaluate(
      `document.querySelector('.tag-management-modal-list button[aria-label="Delete tag"]').click()`
    )
    await waitFor(`window.testStore.getState().javTags.length === 0`)
    await closeTags()
    await waitFor(`!new URLSearchParams(location.search).has('tag_ids')`)
    await stepHistory(-1)
    await waitFor(
      `!new URLSearchParams(location.search).has('tag_ids') && window.testStore.getState().javTags.length === 0`
    )
    assert.deepEqual(await evaluate(`window.testStore.getState().pinnedFilters['jav-list']`), {})
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
