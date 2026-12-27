import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

test(
  'playback menu uses the default player; browser playlists switch copies, advance and reset',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(`document.querySelector('aside button[aria-label="JAV codes"]')`)
    await evaluate(`{
      const wav = new Uint8Array(44 + 8000 * 60).fill(128);
      const header = new DataView(wav.buffer);
      const text = (at, value) => [...value].forEach((letter, i) => wav[at + i] = letter.charCodeAt(0));
      text(0, 'RIFF'); header.setUint32(4, wav.length - 8, true); text(8, 'WAVEfmt ');
      header.setUint32(16, 16, true); header.setUint16(20, 1, true); header.setUint16(22, 1, true);
      header.setUint32(24, 8000, true); header.setUint32(28, 8000, true);
      header.setUint16(32, 1, true); header.setUint16(34, 8, true);
      text(36, 'data'); header.setUint32(40, wav.length - 44, true);
      window.mediaURL = URL.createObjectURL(new Blob([wav], {type:'audio/wav'}));
      window.videoRows = [
        {id:1, location_id:11, filename:'first.mp4', path:'first.mp4', directory:{path:'/videos'}},
        {id:1, location_id:12, filename:'second-copy.mp4', path:'second-copy.mp4', directory:{path:'/videos'}},
        {id:2, location_id:13, filename:'third.mp4', path:'third.mp4', directory:{path:'/videos'}}
      ];
      window.playlistRequests = [];
      window.streamRequests = [];
      window.sessionRequests = [];
      window.screenshotRequests = [];
      window.holdInitialStreams = true;
      const originalFetch = window.fetch;
      window.fetch = async (input, init = {}) => {
        const url = new URL(input, location.origin);
        if (url.pathname === '/videos') return Response.json({items:window.videoRows,total:3});
        if (url.pathname === '/videos/playlist') {
          window.playlistRequests.push(JSON.parse(init.body));
          return Response.json({count:JSON.parse(init.body).items.length});
        }
        if (url.pathname.endsWith('/streams')) {
          window.streamRequests.push(url.pathname + url.search);
          if (window.holdInitialStreams) {
            window.holdInitialStreams = false;
            await new Promise(resolve => window.finishInitialStreams = resolve);
          }
          if (window.failStreams) return Response.json({error_en:'Missing media'}, {status:404});
          return Response.json({location_id:Number(url.searchParams.get('location_id')),
            preferred_kind:'direct', sources:[{kind:'direct',src:window.mediaURL,mime_type:'audio/wav'}]});
        }
        if (url.pathname.includes('/playback-sessions')) {
          window.sessionRequests.push({url:url.pathname, method:init.method, body:JSON.parse(init.body)});
          if (init.method === 'PUT') {
            const total = JSON.parse(init.body).watched_ms;
            const videoId = Number(url.pathname.split('/')[2]);
            setTimeout(() => window.watchTimeSources.filter(source => !source.closed).forEach(source =>
              source.dispatchEvent(new MessageEvent('watched-time', {data:JSON.stringify({
                videos:[{id:videoId,watched_ms:total}],javs:[]
              })}))
            ), 100);
          }
          return Response.json({session_id:'session-' + window.sessionRequests.length});
        }
        if (url.pathname.endsWith('/screenshots') && init.method === 'POST') {
          window.screenshotRequests.push(url.pathname + url.search);
          if (window.delayScreenshot) return new Promise(resolve => window.finishScreenshot = (fail = false) => resolve(fail ? Response.json({error_en:'Capture failed'}, {status:500}) : Response.json({})));
          return Response.json({});
        }
        return originalFetch(input, init);
      };
      window.testStore.setState(state => ({config:{...state.config, default_player:'browser', mpv_enabled:'false', runtime_remote_request:'true', runtime_container:'true'}}));
      window.testStore.getState().loadVideos({force:true});
    }`)
    await waitFor(`document.querySelectorAll('.video-card').length === 3`)
    const selection = `document.querySelector('[role="group"][aria-label="Multiple selection"]')`
    const selectionMenu = `document.querySelector('[role="menu"][aria-label="Selection menu"]')`
    const runSelectionAction = async (text) => {
      const trigger = `${selection}.querySelector('button[aria-label="Selection menu"]')`
      await waitFor(`${trigger} && !${trigger}.disabled`)
      await evaluate(`${trigger}.click()`)
      await waitFor(selectionMenu)
      assert.deepEqual(
        await evaluate(
          `[...${selectionMenu}.querySelectorAll('[role="menuitem"]')].map(item => item.textContent)`
        ),
        ['Select this page', 'Deselect this page', 'Select all pages', 'Deselect all pages']
      )
      const item = `[...${selectionMenu}.querySelectorAll('[role="menuitem"]')].find(item => item.textContent === '${text}')`
      assert.notEqual(await evaluate(`${item}.getAttribute('aria-disabled')`), 'true')
      await evaluate(`${item}.click()`)
      await waitFor(`!${selectionMenu}`)
    }
    const checkSelectionButtons = async (selectFirst, count, listKey) => {
      await waitFor(`!${selection}`)
      assert.equal(
        await evaluate(`Boolean(document.querySelector('button[aria-label$="bulk actions"]'))`),
        false
      )
      for (const action of ['Select this page', 'Select all pages']) {
        await evaluate(selectFirst)
        await waitFor(`${selection}?.textContent.includes('1 selected')`)
        await runSelectionAction(action)
        await waitFor(`${selection}.textContent.includes('${count} selected')`)
        if (action === 'Select this page') {
          await runSelectionAction('Deselect this page')
        } else {
          // Deselecting the current page must retain selections from other pages.
          await evaluate(`{
            window.selectionTestItems = window.testStore.getState().${listKey};
            window.testStore.setState({${listKey}: window.selectionTestItems.slice(0, 1)});
          }`)
          await runSelectionAction('Deselect this page')
          await waitFor(`${selection}.textContent.includes('${count - 1} selected')`)
          await evaluate(`window.testStore.setState({${listKey}: window.selectionTestItems})`)
          await runSelectionAction('Deselect all pages')
        }
        await waitFor(`!${selection}`)
      }
      // A narrower filter must not clear selections outside its results, including
      // when matching results span multiple pages.
      await evaluate(selectFirst)
      await waitFor(selection)
      await runSelectionAction('Select all pages')
      await waitFor(`${selection}.textContent.includes('${count} selected')`)
      const searchKey = listKey === 'videos' ? 'searchTerm' : 'javSearchTerm'
      const pageSizeKey = listKey === 'videos' ? 'pageSize' : 'javPageSize'
      const endpoint = listKey === 'videos' ? '/videos' : '/jav'
      await evaluate(`{
        const state = window.testStore.getState();
        const matches = state.${listKey}.slice(0, -1);
        window.selectionFilterTest = {
          fetch: window.fetch,
          previous: {${searchKey}: state.${searchKey}, ${pageSizeKey}: state.${pageSizeKey}},
          requests: []
        };
        window.fetch = (input, init = {}) => {
          const url = new URL(input, location.origin);
          if (url.pathname === '${endpoint}' && url.searchParams.get('search') === 'selection-test-filter') {
            window.selectionFilterTest.requests.push(url.search);
            const offset = Number(url.searchParams.get('offset')) || 0;
            const limit = Number(url.searchParams.get('limit')) || matches.length;
            return Promise.resolve(Response.json({items: matches.slice(offset, offset + limit), total: matches.length}));
          }
          return window.selectionFilterTest.fetch(input, init);
        };
        window.testStore.setState({${searchKey}: 'selection-test-filter', ${pageSizeKey}: 1});
      }`)
      await waitFor(
        `window.testStore.getState().${listKey}.length === 1 && !${selection}.querySelector('button[aria-label="Selection menu"]').disabled`
      )
      await runSelectionAction('Deselect all pages')
      await waitFor(`${selection}.textContent.includes('1 selected')`)
      assert.ok(await evaluate(`window.selectionFilterTest.requests.length >= 2`))
      if (listKey === 'videos') {
        assert.deepEqual(await evaluate('[...window.testStore.getState().selectedVideoIds]'), [
          'loc:13',
        ])
        assert.deepEqual(
          await evaluate('Object.keys(window.testStore.getState().selectedVideoMeta)'),
          ['loc:13']
        )
      }
      await evaluate(`{
        window.fetch = window.selectionFilterTest.fetch;
        window.testStore.setState(window.selectionFilterTest.previous);
        [...${selection}.querySelectorAll('button')].find(button => button.textContent === 'Clear').click();
      }`)
      await waitFor(`!${selection} && window.testStore.getState().${listKey}.length === ${count}`)
    }
    await checkSelectionButtons(
      'window.testStore.getState().toggleSelectVideo(window.testStore.getState().videos[0])',
      3,
      'videos'
    )
    const playMenu = async (text) => {
      await evaluate(`document.querySelector('button[aria-label="Bulk playback"]').click()`)
      const action = `[...document.querySelectorAll('.MuiMenuItem-root')].find(el => el.textContent === ${JSON.stringify(text)})`
      await waitFor(action)
      assert.notEqual(await evaluate(`${action}.getAttribute('aria-disabled')`), 'true')
      await evaluate(`${action}.click()`)
    }
    const playlist = `document.querySelector('#browser-playlist')`
    const player = `document.querySelector('.video-js')?.player`
    const ready = `!document.querySelector('[data-player-loading]') && ${player}?.readyState() > 0`
    const activeTitle = `${playlist}?.querySelector('[aria-current="true"]')?.title`
    const assertInactivePlayer = async () => {
      assert.deepEqual(
        await evaluate(`({
          source: ${player}.currentSrc(),
          mediaSource: document.querySelector('.vjs-tech').currentSrc,
          paused: ${player}.paused(),
          controls: ${player}.controls(),
          controlBarDisplay: getComputedStyle(document.querySelector('.vjs-control-bar')).display,
        })`),
        { source: '', mediaSource: '', paused: true, controls: false, controlBarDisplay: 'none' }
      )
    }
    await playMenu('Play page')
    await waitFor(
      `window.finishInitialStreams && ${player} && document.querySelector('[data-player-loading]')`
    )
    await assertInactivePlayer()
    assert.equal(
      await evaluate(`getComputedStyle(document.querySelector('.vjs-big-play-button')).display`),
      'none'
    )
    assert.equal(
      await evaluate(`(() => {
      const loading = document.querySelector('[data-player-loading]');
      const rect = loading.getBoundingClientRect();
      return document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2) === loading;
    })()`),
      true
    )
    await evaluate('window.finishInitialStreams()')
    await waitFor(`${activeTitle} === 'first.mp4' && ${ready}`)
    assert.deepEqual(await evaluate('window.playlistRequests'), [])
    assert.equal(await evaluate(`${playlist}.querySelectorAll('li').length`), 3)
    assert.deepEqual(
      await evaluate(
        `Array.from(document.querySelectorAll('.player-header button'), button => button.ariaLabel)`
      ),
      ['Close']
    )
    assert.equal(
      await evaluate(
        `${playlist}.getBoundingClientRect().left < document.querySelector('.player-shell').getBoundingClientRect().left`
      ),
      true
    )
    await evaluate(`window.previousPlayer = ${player}; window.previousContainer = document.querySelector('[data-vjs-player]');
      ${player}.volume(0.6); ${player}.muted(true); ${player}.playbackRate(1.5)`)
    // Exercise the background-tab condition that rejects fullscreen in CI.
    const background = await command('Target.createTarget', { url: 'about:blank' })
    assert.ok(!background.error && background.result?.targetId, JSON.stringify(background))
    // A user gesture alone cannot authorize fullscreen from an inactive tab.
    const activated = await command('Page.bringToFront')
    assert.ok(!activated.error, JSON.stringify(activated))
    const enterFullscreen = async () => {
      const fullscreen = await command('Runtime.evaluate', {
        expression: "document.querySelector('.video-js').requestFullscreen()",
        userGesture: true,
        awaitPromise: true,
        returnByValue: true,
      })
      assert.ok(
        !fullscreen.error && !fullscreen.result?.exceptionDetails,
        JSON.stringify(fullscreen)
      )
      await waitFor('document.fullscreenElement')
      await waitFor('!document.querySelector("#browser-playlist")')
    }
    await enterFullscreen()
    await evaluate("window.dispatchEvent(new KeyboardEvent('keydown',{key:'1'}))")
    await waitFor('document.fullscreenElement.querySelector("#browser-playlist")')
    await command('Target.closeTarget', { targetId: background.result.targetId })
    const assertPlayerState = async () => {
      assert.deepEqual(
        await evaluate(`({
        samePlayer: window.previousPlayer === ${player},
        sameContainer: window.previousContainer === document.querySelector('[data-vjs-player]'),
        disposed: window.previousPlayer.isDisposed(),
        fullscreen: document.fullscreenElement === ${player}.el(),
        muted: ${player}.muted(), volume: ${player}.volume(), rate: ${player}.playbackRate(),
      })`),
        {
          samePlayer: true,
          sameContainer: true,
          disposed: false,
          fullscreen: true,
          muted: true,
          volume: 0.6,
          rate: 1.5,
        }
      )
    }
    // Screenshot feedback is immediate, even while saving is pending.
    await evaluate(
      `window.delayScreenshot = true; window.dispatchEvent(new KeyboardEvent('keydown', {key:'e'}))`
    )
    await waitFor('window.finishScreenshot')
    const screenshotNotice = `document.querySelector('.player-shell').textContent`
    await waitFor(`${screenshotNotice}.includes('Screenshot taken')`)
    // Repeated hotkeys while saving must not create duplicate requests.
    await evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', {key:'e'}))`)
    assert.equal(await evaluate('window.screenshotRequests.length'), 1)
    await evaluate(`${playlist}.querySelectorAll('button')[1].click()`)
    await waitFor(`${activeTitle} === 'second-copy.mp4' && ${ready}`)
    await assertPlayerState()
    await evaluate(`window.finishScreenshot(true); window.delayScreenshot = false`)
    // A failed request from the previous item must not affect the new item.
    assert.equal(await evaluate(`/Screenshot (taken|failed)/.test(${screenshotNotice})`), false)
    assert.deepEqual(await evaluate('window.screenshotRequests'), [
      '/videos/1/screenshots?location_id=11',
    ])
    assert.equal(await evaluate('window.streamRequests.at(-1)'), '/videos/1/streams?location_id=12')
    await evaluate(`${player}.currentTime(${player}.duration() - 0.05); ${player}.play(); void 0`)
    await waitFor(`${activeTitle} === 'third.mp4' && ${ready}`)
    await assertPlayerState()
    await evaluate('document.exitFullscreen()')
    await evaluate(
      `window.delayScreenshot = true; window.dispatchEvent(new KeyboardEvent('keydown', {key:'e'}))`
    )
    await waitFor('window.screenshotRequests.length === 2')
    await waitFor(`${screenshotNotice}.includes('Screenshot taken')`)
    await waitFor(`!${screenshotNotice}.includes('Screenshot taken')`)
    await evaluate('window.finishScreenshot(true)')
    await waitFor(`${screenshotNotice}.includes('Screenshot failed')`)
    // A later attempt replaces the error immediately and can finish successfully.
    await evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', {key:'e'}))`)
    await waitFor('window.screenshotRequests.length === 3')
    await waitFor(`${screenshotNotice}.includes('Screenshot taken')`)
    await evaluate('window.finishScreenshot(); window.delayScreenshot = false')
    assert.equal(
      await evaluate('window.screenshotRequests.at(-1)'),
      '/videos/2/screenshots?location_id=13'
    )
    assert.deepEqual(
      await evaluate(
        `window.sessionRequests.filter(request=>request.method === 'POST').map(request=>[request.url,request.body.location_id])`
      ),
      [
        ['/videos/1/playback-sessions', 11],
        ['/videos/1/playback-sessions', 12],
        ['/videos/2/playback-sessions', 13],
      ]
    )
    assert.ok(
      await evaluate(
        `window.sessionRequests.some(request=>request.method === 'PUT' && request.url.startsWith('/videos/1/playback-sessions/') && request.body.watched_ms > 0)`
      )
    )
    await evaluate(`${player}.trigger('ended')`)
    assert.equal(await evaluate(activeTitle), 'third.mp4')
    await evaluate(`${playlist}.querySelectorAll('button')[1].click()`)
    await waitFor(`${activeTitle} === 'second-copy.mp4' && ${ready}`)
    await evaluate(`{
      const previousFetch = window.fetch;
      window.holdOldStreams = true;
      window.fetch = (input, init) => {
        if (window.holdOldStreams && String(input).includes('/videos/1/streams?location_id=11')) {
          window.holdOldStreams = false;
          return new Promise(resolve => window.finishOldStreams = () => previousFetch(input, init).then(resolve));
        }
        return previousFetch(input, init);
      };
      ${playlist}.querySelectorAll('button')[0].click();
    }`)
    await waitFor('window.finishOldStreams && document.querySelector("[data-player-loading]")')
    await assertInactivePlayer()
    assert.equal(await evaluate(`${player} === window.previousPlayer`), true)
    const screenshotCount = await evaluate('window.screenshotRequests.length')
    await evaluate(
      `window.dispatchEvent(new KeyboardEvent('keydown', {key:'e'})); window.dispatchEvent(new KeyboardEvent('keydown', {key:' '}))`
    )
    assert.equal(await evaluate('window.screenshotRequests.length'), screenshotCount)
    assert.equal(await evaluate(`${player}.paused()`), true)
    await evaluate(`${playlist}.querySelectorAll('button')[1].click()`)
    await waitFor(`${activeTitle} === 'second-copy.mp4' && ${ready}`)
    const sessionCount = await evaluate(
      "window.sessionRequests.filter(request=>request.method === 'POST').length"
    )
    await evaluate('window.finishOldStreams()')
    await waitFor(`${activeTitle} === 'second-copy.mp4' && ${ready}`)
    assert.equal(
      await evaluate("window.sessionRequests.filter(request=>request.method === 'POST').length"),
      sessionCount
    )
    // A failed switch must unload the previous video, not leave it playable under a new title.
    await enterFullscreen()
    await evaluate(`window.failStreams = true; ${player}.trigger('ended')`)
    await waitFor(`document.querySelector('[role="alert"]')?.textContent === 'Missing media'`)
    const openList = `document.fullscreenElement.querySelector('[role="alert"] + button')`
    assert.equal(await evaluate(`${openList}?.textContent`), 'Open playlist')
    await evaluate(`{
      const rect = ${openList}.getBoundingClientRect()
      document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2).click()
    }`)
    await waitFor(`${activeTitle} === 'third.mp4' && !${openList}`)
    await assertInactivePlayer()
    await evaluate(`window.dispatchEvent(new KeyboardEvent('keydown', {key:' '}))`)
    assert.equal(await evaluate(`${player}.paused()`), true)
    assert.equal(
      await evaluate("window.sessionRequests.filter(request=>request.method === 'POST').length"),
      sessionCount
    )
    await evaluate(`window.failStreams = false; ${playlist}.querySelectorAll('button')[1].click()`)
    await waitFor(`${activeTitle} === 'second-copy.mp4' && ${ready}`)
    await evaluate('document.exitFullscreen()')
    await waitFor(`!document.fullscreenElement && ${playlist}`)
    assert.equal(await evaluate(`${player} === window.previousPlayer`), true)
    assert.equal(
      await evaluate(`getComputedStyle(document.querySelector('.vjs-control-bar')).display`),
      'flex'
    )
    assert.ok(
      await evaluate(`(() => {
        const subtitles = document.querySelector('.vjs-subs-caps-button').getBoundingClientRect()
        const toggle = document.querySelector('.vjs-control-bar [aria-controls="browser-playlist"]').getBoundingClientRect()
        return subtitles.width > 0 && toggle.left >= subtitles.right && toggle.left - subtitles.right < 8
      })()`)
    )
    await evaluate(`document.querySelector('button[aria-controls="browser-playlist"]').click()`)
    await waitFor(`!${playlist}`)
    await evaluate(`document.querySelector('button[aria-controls="browser-playlist"]').click()`)
    await waitFor(`${activeTitle} === 'second-copy.mp4'`)
    await command('Emulation.setDeviceMetricsOverride', {
      width: 390,
      height: 844,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await waitFor(`${playlist}.getBoundingClientRect().right <= innerWidth`)
    const close = async () => {
      await evaluate(`document.querySelector('[role="dialog"] button[aria-label="Close"]').click()`)
      await waitFor(`!${player} && !${playlist}`)
      assert.equal(await evaluate('window.previousPlayer.isDisposed()'), true)
    }
    await close()
    await waitFor(`document.querySelector('.video-card .watch-time-icons')`)
    assert.ok(await evaluate('window.testStore.getState().watchedTimes.videos[1] > 0'))
    await command('Emulation.clearDeviceMetricsOverride')

    // A selection from another page only has saved metadata, including its copy ID.
    await evaluate(`{
      window.testStore.setState({selectedVideoIds:new Set(['loc:99','loc:12']), selectedVideoMeta:{
        'loc:99':{video_id:9, location_id:99, label:'off-page.mp4'},
        'loc:12':{video_id:1, location_id:12, label:'second-copy.mp4'}
      }});
    }`)
    await waitFor(`document.querySelector('button[aria-label="Selection actions"]')`)
    await evaluate(`document.querySelector('button[aria-label="Selection actions"]').click()`)
    await waitFor(`document.querySelector('[aria-label="Selected Files"]')`)
    await evaluate(
      `[...document.querySelectorAll('[aria-label="Selected Files"] button')].find(el => el.textContent === 'Play all').click()`
    )
    await waitFor(`${activeTitle} === 'off-page.mp4' && ${ready}`)
    assert.equal(await evaluate('window.streamRequests.at(-1)'), '/videos/9/streams?location_id=99')
    await close()

    // Loading errors retain the list so the user can move to another entry.
    await evaluate('window.failStreams = true')
    await playMenu('Play all')
    await waitFor(
      `${playlist} && document.querySelector('[role="alert"]')?.textContent === 'Missing media'`
    )
    await evaluate(`window.failStreams = false; ${playlist}.querySelectorAll('button')[1].click()`)
    await waitFor(`${activeTitle} === 'second-copy.mp4' && ${ready}`)
    await close()

    for (const defaultPlayer of ['mpv', 'system']) {
      await evaluate(
        `window.testStore.setState(state => ({config:{...state.config, default_player:'${defaultPlayer}', mpv_enabled:'true', desktop_integration_enabled:'true', runtime_remote_request:'false', runtime_container:'false'}}))`
      )
      await playMenu('Play page')
      await waitFor(`window.playlistRequests.at(-1)?.player === '${defaultPlayer}'`)
      assert.deepEqual(
        await evaluate('window.playlistRequests.at(-1).items.map(item => item.location_id)'),
        [11, 12, 13]
      )
      assert.equal(await evaluate(`Boolean(${playlist})`), false)
    }
    await evaluate(`{
      window.testStore.setState(state => ({config:{...state.config, default_player:'browser', mpv_enabled:'false'}}));
      const previousFetch = window.fetch;
      window.fetch = async (input, init = {}) => {
        const url = new URL(input, location.origin);
        if (url.pathname === '/jav') return Response.json({items:[
          {id:1,code:'ABC-001',title:'Multipart',videos:window.videoRows,tags:[],idols:[]},
          {id:2,code:'ABC-002',title:'No videos',videos:[],tags:[],idols:[]}
        ],total:2});
        return previousFetch(input, init);
      };
      document.querySelector('aside button[aria-label="JAV"]').click();
    }`)
    await waitFor(`document.querySelectorAll('.jav-card').length === 2`)
    await checkSelectionButtons(
      `document.querySelector('.jav-card [role="checkbox"]').click()`,
      2,
      'javItems'
    )
    await evaluate(`document.querySelector('button[aria-label="Bulk playback"]').click()`)
    const javPlayAll = `[...document.querySelectorAll('.MuiMenuItem-root')].find(el => el.textContent === 'Play all')`
    await waitFor(javPlayAll)
    await evaluate(`${javPlayAll}.click()`)
    await waitFor(`${activeTitle} === 'first.mp4' && ${ready}`)
    assert.equal(await evaluate(`${playlist}.querySelectorAll('li').length`), 3)
    assert.equal(await evaluate('window.playlistRequests.length'), 2)
    await close()
    // Clicking a multipart JAV now starts the whole browser playlist too.
    await evaluate(`document.querySelector('.jav-card button[aria-label="Play"]').click()`)
    await waitFor(`${activeTitle} === 'first.mp4' && ${ready}`)
    assert.equal(await evaluate(`${playlist}.querySelectorAll('li').length`), 3)
    await close()
    assert.deepEqual(await evaluate('window.appErrors'), [])
  }
)
