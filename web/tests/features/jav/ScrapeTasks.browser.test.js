import test from 'node:test'
import assert from 'node:assert/strict'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

async function openDirectoryTasks(waitFor, evaluate, title) {
  const openTask = `Array.from(document.querySelectorAll('[aria-labelledby="global-settings-title"] section button')).find(b=>b.textContent==='${title}')`
  await waitFor(openTask)
  assert.equal(
    await evaluate(
      `document.querySelector('[aria-labelledby="global-settings-title"] aside').textContent.includes('${title}')`
    ),
    false
  )
  await evaluate(openTask + '.click()')
  return openTask
}

test(
  'shared movie steps update live and retry keeps the same file open',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 760,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Emulation.setEmulatedMedia', {
      features: [{ name: 'prefers-reduced-motion', value: 'no-preference' }],
    })
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    const settings = 'document.querySelector(\'aside button[aria-label="Settings"]\')'
    await waitFor(settings + ' && window.testStore.getState().config.video_page_size')
    await evaluate(`{
 const originalFetch=window.fetch;
 const Original=window.EventSource;
 window.EventSource=class {constructor(url){if(url!='/jav/scrape/events')return new Original(url);window.events=this}close(){}};
 window.done=false;
 window.batch=3;
 window.fetch=async(input,init={})=>{
 const path=new URL(input,location.origin).pathname;
 if(path==='/directories')return Response.json([{id:8,path:'/media/test',enabled:true}])
 const batch={id:window.batch,total:1,done:window.done?1:0,trigger:'manual',status:window.done?'completed':'running',started:Date.now()};
 const row={id:7,can_retry:!!window.available,scan_id:window.batch,filename:'ABC-001-CD2.mp4',jav_id:1,job_started:1,file_step_count:0,shared:true,file_status:window.done?"success":"running",status:window.done?"partial":"running",started:batch.started,finished:window.done?Date.now():0};
 if(path.endsWith('/tasks'))return Response.json({scan:batch,retrying:!!window.bulkRetry,tasks:[row],total:1,counts:{[row.status]:1,pending_scrape:window.bulkRetry && !window.emptyQueue?1:0}});
 if(path==='/jav/scrape/tasks/7')return Response.json({...row,steps:[{id:1,name:'series',reused:window.done,status:window.done?'failed':'running',attempts:[{provider:'javbus',code:'ABC-001',status:'success',duration_ms:42}]}]});
 if(path==='/jav/scrape/directories/8/retry'&&init.method==='POST'){window.bulkRetry=true;return Response.json({count:1},{status:202})}
 if(path==='/jav/scrape/tasks/7/retry'&&init.method==='POST'){window.retried=true;window.done=false;return Response.json({id:7})}
 return originalFetch(input,init)
 };
 ${settings}.click()
 }`)
    const button = (text) =>
      `Array.from(document.querySelectorAll('[aria-labelledby="directory-scrapes-title"] button')).find(b=>b.textContent.includes('${text}'))`
    await openDirectoryTasks(waitFor, evaluate, 'Scrape tasks')
    await waitFor(button('ABC-001-CD2.mp4'))
    await evaluate(button('ABC-001-CD2.mp4') + '.click()')
    await waitFor(
      "document.body.innerText.includes('Steps marked “Shared” run once') && document.body.innerText.includes('JavBus')"
    )
    assert.equal(await evaluate(button('Cancel task') + '===undefined'), true)
    assert.equal(await evaluate(button('Stop') + '!==undefined'), true)
    await evaluate('window.done=true; window.events.onmessage()')
    await waitFor(button('Retry task') + '?.disabled')
    await evaluate('window.available=true; window.events.onmessage()')
    await waitFor(button('Retry task') + '?.disabled === false')
    await waitFor(button('Retry all') + '?.disabled === false')
    assert.match(
      await evaluate(button('Retry all') + '.parentElement.innerText'),
      /1 partial, 0 failed/
    )
    const processing = button('In progress')
    const sweep = processing + '.getAnimations({subtree:true})[0]'
    await evaluate(button('Retry all') + '.click()')
    await waitFor(button('In progress 1'))
    assert.equal(await evaluate(sweep + '?.playState'), 'running')
    await evaluate(`window.retrySweep=${sweep}; window.emptyQueue=true; window.events.onmessage()`)
    await waitFor(button('In progress 0'))
    assert.equal(await evaluate(`${sweep} === window.retrySweep`), true)
    assert.equal(await evaluate(button('Retry all') + '.disabled'), true)
    await waitFor("document.body.innerText.includes('Previous result')")
    await evaluate('window.bulkRetry=false; window.events.onmessage()')
    await waitFor(button('Retry all') + '?.disabled === false')
    assert.equal(await evaluate(sweep + ' === undefined'), true)
    await evaluate(button('Retry task') + '.click()')
    await waitFor("window.retried && document.body.innerText.includes('Scrape details')")
    assert.equal(await evaluate('window.batch'), 3)
    assert.equal(await evaluate(button('Retry step') + '===undefined'), true)
  }
)

test(
  'shrinking results clear the invalid task page while the corrected page loads or fails',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 760,
      deviceScaleFactor: 1,
      mobile: false,
    })
    await command('Emulation.setEmulatedMedia', {
      features: [{ name: 'prefers-reduced-motion', value: 'no-preference' }],
    })
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    const settings = 'document.querySelector(\'aside button[aria-label="Settings"]\')'
    await waitFor(settings + ' && window.testStore.getState().config.video_page_size')
    await evaluate(`{
      const original = window.fetch, Source = window.EventSource
      window.EventSource = class {
        constructor(url) {
          if (url !== '/jav/scrape/events') return new Source(url)
          window.events = this
        }
        close() {}
      }
      const scan = {id: 1, status: 'running', total: 51, done: 0, started: Date.now()}
      const rows = Array.from({length: 51}, (_, index) => ({
        id: index + 1, scan_id: 1, filename: 'task-' + (index + 1) + '.mp4', status: 'running'
      }))
      window.fetch = async (input, init) => {
        const url = new URL(input, location.origin)
        if (url.pathname === '/directories') return Response.json([{id: 8, path: '/media/test', enabled: true}])
        if (url.pathname === '/jav/scrape/tasks/51') return Response.json(rows[50])
        if (url.pathname !== '/jav/scrape/tasks') return original(input, init)
        const offset = Number(url.searchParams.get('offset'))
        if (window.shrunk && !offset && !window.failPage) {
          return new Promise(resolve => {
            window.failPage = () => resolve(Response.json({error: 'Failed'}, {status: 500}))
          })
        }
        const total = window.shrunk ? 50 : 51
        const tasks = rows.slice(offset, Math.min(total, offset + 50))
        return Response.json({scan, tasks, total, counts: {running: total}})
      }
      ${settings}.click()
    }`)
    await openDirectoryTasks(waitFor, evaluate, 'Scrape tasks')
    const modal = 'document.querySelector(\'[aria-labelledby="directory-scrapes-title"]\')'
    await waitFor(modal + '?.textContent.includes("In progress 51")')
    await evaluate(`void (window.dialog = ${modal})`)
    const processing = `[...dialog.querySelectorAll('button[aria-pressed]')].find(b => b.textContent.startsWith('In progress'))`
    const list = `dialog.querySelector('[aria-label="Task list"]')`
    await evaluate(`${processing}.click()`)
    await waitFor(`${processing}.getAttribute('aria-pressed') === 'true'`)
    await evaluate(`dialog.querySelector('[aria-label="Next page"]').click()`)
    await waitFor(`${list}.textContent.includes('task-51.mp4')`)
    await evaluate(`${list}.querySelector('button').click()`)
    await waitFor(`${list}.textContent.includes('Scrape details')`)
    const sweep = `${processing}.getAnimations({subtree: true})[0]`
    await evaluate(`window.sweep = ${sweep}; window.shrunk = true; window.events.onmessage()`)
    await waitFor('window.failPage')
    assert.equal(await evaluate(`${list}.querySelectorAll('button').length`), 0)
    assert.equal(await evaluate(`${list}.textContent`), 'Loading…')
    assert.equal(await evaluate(`${processing}.textContent`), 'In progress 50')
    assert.match(await evaluate('dialog.textContent'), /1–50 of 50/)
    await evaluate('window.failPage()')
    await waitFor("dialog.querySelector('[role=alert]')")
    assert.equal(await evaluate(`${list}.textContent`), '')
    assert.equal(
      await evaluate(`window.sweep.playState === 'running' && window.sweep === ${sweep}`),
      true
    )
    await evaluate('window.events.onmessage()')
    await waitFor(`${list}.textContent.includes('task-1.mp4')`)
    assert.equal(await evaluate(`${list}.querySelector('button span').textContent`), '1')
    assert.equal(await evaluate("dialog.querySelector('[role=alert]')"), null)
  }
)

test(
  'directory scrape modal shows progress only while scanning and preserves pagination',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    const settings = 'document.querySelector(\'aside button[aria-label="Settings"]\')'
    await waitFor(settings + ' && window.testStore.getState().config.video_page_size')
    await evaluate(`{
 const original=window.fetch, Source=window.EventSource;
 window.EventSource=class {constructor(url){if(url!='/jav/scrape/events')return new Source(url);window.events=this}close(){}};
 window.updated=false;
 window.directoryReads=0;
 const started=Date.now()-5000
 window.fetch=async (input,init)=>{
 const url=new URL(input,location.origin)
 if(url.pathname==='/directories'){
 window.directoryReads++
 return Response.json([{id:8,path:'/media/test',enabled:true,missing:!!window.missing}])
 }
 const batch={id:window.newScan?24:23,total:601,done:window.updated?601:1,status:window.updated?'success':'running',trigger:'manual',started:started-3660000,finished:window.updated?started+7000:0}
 if(url.pathname==='/jav/scrape/tasks'){
 if(window.emptyQueue)return Response.json({scan:batch,tasks:[],total:0,counts:{}})
 const offset=Number(url.searchParams.get('offset'))
 const status=url.searchParams.get('status')
 if(status==='unprocessed')return Response.json({scan:window.updated?{...batch,...window.scanResult}:batch,tasks:[],total:0,counts:{}})
 const tasks=Array.from({length:offset===600?1:50},(_,i)=>({id:100+i+offset,filename:(window.newScan?'new-':'video-')+(offset+i)+'.mp4',status:batch.status,jav_id:1,code:window.updated?'ABC-001':''}))
 Object.assign(tasks[0],{started,finished:batch.finished})
 if(!window.updated){
 Object.assign(tasks[0],{status:'pending_enrichment'})
 Object.assign(tasks[1],{status:'pending_scrape',jav_id:0})
 Object.assign(tasks[2],{status:'pending_cover'})
 Object.assign(tasks[3],{current:'series'})
 }
 if(window.scanResult?.status==='canceled')Object.assign(tasks[0],{status:'unmatched',jav_id:0,code:'XYZ-999'})
 const counts=window.scanResult?.status==='canceled'?{success:663,unmatched:14,unprocessed:1008}:window.scanResult?.status==='failed'?{success:600,failed:1}:window.updated?{success:601}:{running:597,failed:1,pending_scrape:1,pending_cover:1,pending_enrichment:1}
 if(status==='processed'&&!window.updated)return Response.json({scan:batch,tasks:[{...tasks[0],status:'failed',filename:'failed.mp4'}],total:1,counts})
 return Response.json({scan:window.updated?{...batch,status:"completed",...window.scanResult}:batch,tasks,total:status==='processing'?600:Object.values(counts).reduce((a,b)=>a+b,0),counts})
 }
 return original(input,init)
 }
 ${settings}.click()
 }`)
    const openTask = await openDirectoryTasks(waitFor, evaluate, 'Scrape tasks')
    const modal = 'document.querySelector(\'[aria-labelledby="directory-scrapes-title"]\')'
    await waitFor(modal + '?.textContent.includes("video-49.mp4")')
    await evaluate(`void (window.dialog=${modal})`)
    const viewport = (width) =>
      command('Emulation.setDeviceMetricsOverride', {
        width,
        height: 760,
        deviceScaleFactor: 1,
        mobile: false,
      })
    await viewport(1280)
    const overview = "dialog.querySelectorAll('section button[aria-pressed]')"
    await waitFor(`${overview}.length > 0`)
    assert.deepEqual(
      await evaluate(`[...${overview}].slice(0,3).map(button => button.textContent)`),
      ['This scan 601', 'In progress 600', 'Processed 1']
    )
    assert.doesNotMatch(await evaluate('dialog.textContent'), /Unprocessed/)
    const animatedFilters = `[...${overview}].filter(button => button.getAnimations({ subtree: true }).length).map(button => button.textContent)`
    const setMotion = (value) =>
      command('Emulation.setEmulatedMedia', {
        features: [{ name: 'prefers-reduced-motion', value }],
      })
    await setMotion('reduce')
    assert.deepEqual(await evaluate(animatedFilters), [])
    await setMotion('no-preference')
    assert.deepEqual(await evaluate(animatedFilters), ['In progress 600'])
    await evaluate('window.emptyQueue=true;window.events.onmessage()')
    await waitFor(`${overview}[1].textContent === 'In progress 0'`)
    assert.deepEqual(await evaluate(animatedFilters), ['In progress 0'])
    await evaluate('window.emptyQueue=false;window.events.onmessage()')
    await waitFor(`${overview}[1].textContent === 'In progress 600'`)
    await evaluate(`${overview}[1].click()`)
    await waitFor('dialog.textContent.includes("1–50 of 600")')
    assert.equal(await evaluate(`${overview}[1].getAttribute('aria-pressed')`), 'true')
    assert.deepEqual(await evaluate(animatedFilters), ['In progress 600'])
    const results = `dialog.querySelector('section [role="group"][aria-label="Processed"]')`
    await evaluate(`${results}.querySelector('button').click()`)
    await waitFor('dialog.innerText.includes("failed.mp4")')
    assert.deepEqual(
      await evaluate(
        `[...dialog.querySelectorAll('section button[aria-pressed="true"]')].map(button=>button.textContent)`
      ),
      ['Processed 1']
    )
    assert.match(await evaluate(`${results}.innerText`), /Failed\s+1/)
    await evaluate(`${overview}[0].click()`)
    await waitFor('dialog.textContent.includes("1–50 of 601")')
    await evaluate(`{
 window.list=dialog.querySelector('[aria-label="Task list"]')
 window.readsOnOpen=window.directoryReads
 window.timerText=()=>list.querySelector('button').lastElementChild.textContent
 window.firstTime=timerText()
 window.nextPage=dialog.querySelector('[aria-label="Next page"]')
 window.topBefore=nextPage.getBoundingClientRect().top
 list.scrollTop=420
 }`)
    const assertNoScanProgress = async () => {
      assert.equal(await evaluate("dialog.querySelector('section progress, section time')"), null)
      assert.doesNotMatch(
        await evaluate("dialog.querySelector('section').textContent"),
        /Last scan|Stopped|Finished at|Processing|Progress|Elapsed/
      )
    }
    const retryHint = "dialog.textContent.includes('Retry all')"
    assert.equal(await evaluate(retryHint), false)
    assert.match(await evaluate("dialog.querySelector('section').innerText"), /Processing/)
    assert.match(await evaluate("dialog.querySelector('section').innerText"), /Elapsed /)
    assert.ok(await evaluate("dialog.querySelector('progress').offsetHeight<=6"))
    assert.equal(
      await evaluate(
        'dialog.textContent.includes("/media/test") && !dialog.querySelector(\'[aria-label="Directory"]\') && list.clientHeight>0 && list.scrollTop===420 && topBefore<list.getBoundingClientRect().top'
      ),
      true
    )
    const taskText = await evaluate('list.innerText')
    assert.match(taskText, /Awaiting enrichment/)
    assert.match(taskText, /Awaiting cover download/)
    assert.match(taskText, /Awaiting scrape/)
    assert.match(taskText, /Running · Find series/)
    assert.doesNotMatch(taskText, /In progress/)
    assert.ok(
      await evaluate(
        `dialog.querySelector('progress').value===1 && dialog.querySelector('progress').max===601`
      )
    )
    assert.ok(await evaluate("list.querySelector('button').offsetHeight <= 44"))
    assert.ok(await evaluate("dialog.querySelector('input[type=search]').offsetWidth <= 224"))
    await waitFor('timerText()!==firstTime')
    assert.equal(await evaluate('window.directoryReads'), await evaluate('window.readsOnOpen'))
    await evaluate('window.updated=true;window.events.onmessage()')
    await waitFor('list.textContent.includes("ABC-001")')
    assert.deepEqual(await evaluate(animatedFilters), [])
    assert.equal(await evaluate('timerText()'), '00:07')
    await assertNoScanProgress()
    assert.equal(await evaluate(retryHint), false)
    assert.equal(
      await evaluate(
        'nextPage.getBoundingClientRect().top<topBefore && list.scrollTop===420 && dialog.scrollTop===0'
      ),
      true
    )
    await evaluate('nextPage.click()')
    await waitFor('dialog.textContent.includes("video-50.mp4")')
    assert.equal(
      await evaluate('dialog.querySelector(\'[aria-label="Task list"] button span\').textContent'),
      '51'
    )
    await waitFor(`dialog.querySelector('button[aria-pressed]').offsetHeight>0`)
    assert.deepEqual(await evaluate(`[...${overview}].map(button => button.textContent)`), [
      'All 601',
      'Unprocessed 0',
      'In progress 0',
      'Processed 601',
      'Success 601',
      'Partial 0',
      'Failed 0',
      'Unmatched 0',
      'Skipped 0',
    ])
    assert.ok(
      await evaluate(`{
        const filters = [...${overview}]
        const groups = [...filters.slice(0, 3), ${results}].map(item => item.getBoundingClientRect())
        const row = ${results}.parentElement
        groups.every(group => group.top === groups[0].top && group.height === groups[0].height)
          && filters.slice(3).every(button => ${results}.contains(button))
          && row.scrollWidth === row.clientWidth
      }`)
    )
    assert.ok(
      await evaluate(
        `dialog.querySelector('button[aria-pressed]').offsetHeight<=28 && getComputedStyle(dialog.querySelector('button[aria-pressed]')).fontSize==='11px' && parseFloat(getComputedStyle(dialog.querySelector('input[type=search]')).fontSize)<=12`
      )
    )
    await waitFor(`dialog.querySelector('[aria-label="Last page"]')`)
    assert.ok(
      await evaluate(`dialog.querySelector('[aria-label="Task list"] button').offsetHeight <= 36`)
    )
    await evaluate(`dialog.querySelector('[aria-label="Last page"]').click()`)
    await waitFor(
      'dialog.textContent.includes("video-600.mp4") && dialog.textContent.includes("601–601 of 601")'
    )
    await evaluate(`dialog.querySelector('[aria-label="First page"]').click()`)
    await waitFor('dialog.textContent.includes("video-0.mp4")')
    await evaluate(`dialog.querySelector('[aria-label="Go to page 3"]').click()`)
    await waitFor('dialog.textContent.includes("video-100.mp4")')
    await viewport(375)
    await waitFor(
      `!dialog.querySelector('[aria-label="Last page"]') && dialog.querySelector('select')`
    )
    assert.deepEqual(
      await evaluate(
        `[...dialog.querySelectorAll('select[aria-label="Status"] option')].map(option => option.value)`
      ),
      [
        '',
        'unprocessed',
        'processing',
        'processed',
        'success',
        'partial',
        'failed',
        'unmatched',
        'skipped',
      ]
    )
    assert.equal(
      await evaluate(
        `dialog.scrollWidth===dialog.clientWidth && dialog.querySelector('input[type=search]').offsetWidth>120 && dialog.querySelector('[aria-label="Task list"]').clientHeight>200`
      ),
      true
    )
    await evaluate('window.newScan=true;window.events.onmessage()')
    await waitFor('dialog.textContent.includes("new-100.mp4")')
    await evaluate(
      'window.scanResult={status:"canceled",done:12,total:37,error:"context canceled"};window.events.onmessage()'
    )
    await waitFor('dialog.textContent.includes("Unprocessed 1008")')
    assert.equal(
      await evaluate(`dialog.querySelector('option[value="processed"]').textContent`),
      'Processed 677'
    )
    await assertNoScanProgress()
    assert.equal(await evaluate("dialog.querySelector('section').offsetHeight"), 0)
    assert.equal(await evaluate(retryHint), false)
    assert.doesNotMatch(await evaluate('dialog.textContent'), /context canceled/)
    const currentList = `dialog.querySelector('[aria-label="Task list"]').textContent`
    assert.doesNotMatch(await evaluate(currentList), /XYZ-999/)
    assert.match(await evaluate(currentList), /ABC-001/)
    const statusSelect = `dialog.querySelector('select[aria-label="Status"]')`
    await evaluate(
      `${statusSelect}.value='unprocessed';${statusSelect}.dispatchEvent(new Event('change',{bubbles:true}))`
    )
    await waitFor('dialog.textContent.includes("0–0 of 0")')
    await evaluate('window.updated=false;window.scanResult=null;window.events.onmessage()')
    await waitFor('dialog.textContent.includes("new-0.mp4")')
    assert.equal(await evaluate(`${statusSelect}.selectedOptions[0].textContent`), 'This scan 601')
    assert.doesNotMatch(await evaluate('dialog.textContent'), /Unprocessed/)
    await evaluate(
      'window.updated=true;window.scanResult={status:"failed",error:"directory read failed"};window.events.onmessage()'
    )
    await waitFor('dialog.textContent.includes("directory read failed")')
    await assertNoScanProgress()
    assert.match(await evaluate('dialog.innerText'), /directory read failed/)
    assert.equal(await evaluate(retryHint), true)
    assert.match(await evaluate('dialog.innerText'), /0 partial, 1 failed/)
    assert.ok(
      await evaluate(
        `dialog.scrollWidth===dialog.clientWidth && dialog.querySelector('input[type=search]').offsetWidth>120`
      )
    )
    assert.equal(await evaluate('window.directoryReads'), await evaluate('window.readsOnOpen'))
    await evaluate('window.missing=true')
    await evaluate('dialog.querySelector(\'button[aria-label="Close"]\').click()')
    await waitFor('!' + modal + ' && ' + openTask)
    await waitFor('window.directoryReads > window.readsOnOpen')
    await waitFor("document.body.innerText.includes('Missing')")
    await evaluate(openTask + '.click()')
    await waitFor(modal + "?.innerText.includes('directory read failed')")
    assert.equal(
      await evaluate(
        `[...${modal}.querySelectorAll('button')].find(button => button.textContent === 'Retry all').disabled`
      ),
      true
    )
  }
)

test(
  'Chinese step details explain shared results, missing metadata, and errors',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    const { result: version } = await command('Browser.getVersion')
    await command('Emulation.setUserAgentOverride', {
      userAgent: version.userAgent,
      acceptLanguage: 'zh-CN,zh',
    })
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    const settings = 'document.querySelector(\'aside button[aria-label="设置"]\')'
    await waitFor(settings + ' && window.testStore.getState().config.video_page_size')
    await evaluate(`{
 const original=window.fetch
 const batch={id:1,status:'partial',trigger:'manual',started:1000,finished:10000}
 const row={id:22,filename:'ABC-001.mp4',scan_id:1,jav_id:1,job_started:1,file_step_count:1,shared:true,status:'partial',finished:10000}
 const steps=[
 {name:'idols',status:'success',data:{actors:['A, B','C']}},
 {name:'series_studio',status:'skipped',skip_reason:'no_series'},
 {name:'series',status:'not_found',attempts:[{provider:'avbase',code:'ABC-001',status:'success',duration_ms:21}]},
 {name:'studio',status:'success',data:{studios:['示例片商','Studio']}},
 {name:'cover',status:'failed',error:'context deadline exceeded '+ 'x'.repeat(150)},
 {name:'link',status:'success',data:{code:'ABC-001'}},
 {name:'metadata',status:'success',data:{code:'ABC-001',title:'测试 · 标题'},attempts:[{provider:'javbus',status:'not_found'},{provider:'avmoo',status:'success'}]},
 ].reverse().map((s,id)=>({id:id+1,started:1000,finished:1100,...s}))
 window.fetch=async (input,init)=>{
 const path=new URL(input,location.origin).pathname
 if(path==='/directories')return Response.json([{id:8,path:'/media/test',enabled:true}])
 if(path==='/jav/scrape/tasks')return Response.json({scan:batch,tasks:[row],total:1,counts:{partial:1}})
 if(path==='/jav/scrape/tasks/22' && window.lookupFailure)return Response.json({...row,status:'failed',shared:false,steps:[
 {name:'check',status:'success'},
 {name:'identify',status:'success',data:{codes:['FUN-2048','FUN2048'],codes_by_group:{uncensored:['FUN2048','FUN-2048'],censored:['FUN-2048'],fc2:null}}},
 {name:'local',status:'not_found'},
 {name:'metadata',status:'failed',error:'resolve jav provider=avsox code=FUN2048: request failed',attempts:[
 {provider:'javbus',code:'FUN-2048',code_group:'censored',status:'not_found',cached:true,duration_ms:0},
 {provider:'javbus',code:'FUN2048',code_group:'uncensored',status:'not_found',duration_ms:866},
 {provider:'avsox',code:'FUN2048',code_group:'uncensored',status:'failed',duration_ms:6700},
 {provider:'javbus',code:'FUN-2048',code_group:'uncensored',status:'not_found',cached:true,duration_ms:0},
 {provider:'avsox',code:'FUN-2048',code_group:'uncensored',status:'not_found',duration_ms:8440},
 ]}],file_step_count:4})
 if(path==='/jav/scrape/tasks/22' && window.unmatched)return Response.json({...row,status:'unmatched',steps:[{name:'identify',status:'success',data:{codes:['ABC-001']}},{name:'link_mismatch',status:'success',data:{code:'ABC-002'}},{name:'metadata',status:'not_found'},{name:'clear_link',status:'success',data:{code:'ABC-002'}}],file_step_count:4})
 if(path==='/jav/scrape/tasks/22')return Response.json({...row,steps:window.rescan ? [{name:'check',status:'success'},{name:'existing_link',status:'success',data:{code:'ABC-001'}},...steps.slice(2,4),{name:'series',status:'success',data:{series:'示例系列'}},{name:'series_studio',status:'success',data:{studio:'示例片商',series:'示例系列'}},steps.at(-1)] : steps,file_step_count:2})
 return original(input,init)
 }
 ${settings}.click()
 }`)
    const button = (text) =>
      `[...document.querySelectorAll('[aria-labelledby="directory-scrapes-title"] button')].find(b=>b.textContent.includes('${text}'))`
    await openDirectoryTasks(waitFor, evaluate, '刮削任务')
    await waitFor(button('ABC-001.mp4'))
    assert.match(
      await evaluate(button('全部重试') + '.parentElement.innerText'),
      /1 个任务部分成功，0 个失败/
    )
    await evaluate(button('ABC-001.mp4') + '.click()')
    const list = 'document.querySelector(\'[aria-label="任务列表"]\')'
    await waitFor(list + '?.innerText.includes("等待响应超时")')
    assert.ok(!(await evaluate('document.body.textContent.includes("独立影片")')))
    const lookups = list + `.querySelectorAll('ol[aria-label="数据源查询记录"] > li')`
    assert.deepEqual(
      await evaluate(
        `Array.from(${lookups}, item => [item.children[0].textContent, item.children[1].textContent])`
      ),
      [
        ['1', 'JavBus'],
        ['2', 'Avmoo'],
      ]
    )
    const step = list + '.querySelector("ol:not([aria-label]) > li:nth-child(2)")'
    await evaluate(list + '.style.width="780px"')
    assert.ok(await evaluate(step + '.offsetHeight <= 32'))
    await evaluate(list + '.style.width="320px"')
    assert.ok(await evaluate(step + '.offsetHeight > 32'))
    assert.ok(await evaluate(list + '.scrollWidth <= ' + list + '.clientWidth'))
    await evaluate(list + '.style.removeProperty("width")')
    const text = await evaluate(list + '.innerText')
    for (const expected of [
      'ABC-001 · 测试 · 标题',
      '此文件已关联到 ABC-001',
      '未找到系列名称',
      'AVBASE',
      '查到影片',
      '已关联演员 A, B、C',
      '已补全片商。查询到的名称为 示例片商 / Studio',
      '重试任务',
      '结果会同步到每个文件的任务中',
    ])
      assert.ok(text.includes(expected), text)
    assert.match(text, /共 7 个步骤/)
    assert.match(text, /设置系列所属片商/)
    assert.match(text, /影片未关联系列，无需补全。/)
    assert.ok(text.indexOf('此文件已关联到') < text.indexOf('已关联演员'))
    assert.doesNotMatch(
      text,
      /cooldown|1 小时|24 小时|context deadline exceeded|执行时间与任务编号|Job #|not_found/
    )
    await evaluate(list + '.style.width="320px"')
    await evaluate(list + '.querySelector("summary").click()')
    await waitFor(list + '.innerText.includes("context deadline exceeded")')
    assert.ok(await evaluate(list + '.scrollWidth <= ' + list + '.clientWidth'))
    await evaluate(button('ABC-001.mp4') + '.click()')
    await waitFor('!' + list + '.querySelector("ol")')
    await evaluate('window.rescan=true;' + button('ABC-001.mp4') + '.click()')
    await waitFor(list + '.innerText.includes("此视频之前已关联 ABC-001。")')
    const rescan = await evaluate(list + '.innerText')
    assert.doesNotMatch(rescan, /查找本地影片|关联视频文件/)
    assert.match(rescan, /已关联系列「示例系列」/)
    assert.match(rescan, /已将「示例片商」设置为系列「示例系列」的所属片商。/)
    assert.match(rescan, /共 7 个步骤/)
    await evaluate(button('ABC-001.mp4') + '.click()')
    await waitFor('!' + list + '.querySelector("ol")')
    await evaluate('window.unmatched=true;' + button('ABC-001.mp4') + '.click()')
    await waitFor(list + '.innerText.includes("已解除此视频与 ABC-002 的关联。")')
    assert.match(await evaluate(list + '.innerText'), /原关联番号 ABC-002 与本次识别的番号不匹配/)
    assert.match(await evaluate(list + '.innerText'), /候选番号为 ABC-001/)
    await evaluate(button('ABC-001.mp4') + '.click()')
    await waitFor('!' + list + '.querySelector("ol")')
    await evaluate('window.lookupFailure=true;' + button('ABC-001.mp4') + '.click()')
    await waitFor(list + '.innerText.includes("Avsox 查询失败。其余查询均未匹配。")')
    const groups = list + `.querySelectorAll('ul[aria-label="候选番号"] > li')`
    assert.deepEqual(
      await evaluate(
        `Array.from(${groups}, item => Array.from(item.children, span => span.textContent))`
      ),
      [
        ['有码规则', 'FUN-2048'],
        ['无码规则', 'FUN2048、FUN-2048'],
      ]
    )
    assert.doesNotMatch(await evaluate(list + '.innerText'), /候选番号为/)
    assert.deepEqual(
      await evaluate(
        `Array.from(${lookups}, item => Array.from(item.children, span => span.textContent))`
      ),
      [
        ['1', '有码规则', 'JavBus', 'FUN-2048', '未匹配', '来自缓存', '不足 1 毫秒'],
        ['2', '无码规则', 'JavBus', 'FUN2048', '未匹配', '866 毫秒'],
        ['3', '无码规则', 'Avsox', 'FUN2048', '查询失败', '6.7 秒'],
        ['4', '无码规则', 'JavBus', 'FUN-2048', '未匹配', '来自缓存', '不足 1 毫秒'],
        ['5', '无码规则', 'Avsox', 'FUN-2048', '未匹配', '8.44 秒'],
      ]
    )
    assert.ok(await evaluate(list + '.scrollWidth <= ' + list + '.clientWidth'))
  }
)

test(
  'video card shows and retries only its own location even when another copy has history',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    await waitFor('document.querySelector(\'aside button[aria-label="JAV codes"]\')')
    await evaluate(`{
 const original=window.fetch
 const files=[1,2].map(id=>({id,location_id:id,video_id:9,filename:'copy-'+id+'.mp4',directory_path:'/videos',status:'success',finished:100,steps:[]}))
 window.fetch=async(input,init)=>{
 const path=new URL(input,location.origin).pathname
 if(path==='/videos')return Response.json({items:[{id:9,location_id:2,filename:'copy-2.mp4',path:'copy-2.mp4',directory:{id:1,path:'/videos'},tags:[]}],total:1})
 if(path==='/jav/scrape/videos/9/tasks')return Response.json(files)
 if(path==='/videos/9/scrape'){
   window.submission=JSON.parse(init.body)
   return Response.json({error_en:'A scrape is already running'},{status:409})
 }
 if(path==='/videos/9/jav-scrape' && init.method==='PATCH'){
   window.saved=JSON.parse(init.body)
   return Response.json({jav_scrape_override:'XYZ-123'})
 }
 if(path.startsWith('/jav/scrape/tasks/')){window.detailId=Number(path.split('/').at(-1));return Response.json(files[window.detailId-1])}
 return original(input,init)
 }
 window.testStore.getState().loadVideos({force:true})
 }`)
    const settings = `document.querySelector('.video-card [aria-label="Video scrape"]')`
    await waitFor(settings)
    await evaluate(settings + '.click()')
    const dialog = `document.querySelector('[role="dialog"][aria-label="Video scrape"]')`
    const location = dialog + `?.querySelector('select[aria-label="File location"]')`
    await waitFor(dialog + "?.innerText.includes('Scrape again')")
    assert.equal(await evaluate('window.detailId'), 2)
    assert.equal(await evaluate(location), null)
    assert.ok(await evaluate(dialog + ".innerText.includes('copy-2.mp4')"))
    assert.equal(await evaluate(dialog + ".querySelector('[aria-expanded]').ariaExpanded"), 'true')
    const button = (text) =>
      `[...${dialog}.querySelectorAll('button')].find(b=>b.textContent==='${text}')`
    await evaluate(button('Scrape again') + '.click()')
    await waitFor(dialog + ".innerText.includes('A scrape is already running')")
    assert.equal(await evaluate('window.submission.location_id'), 2)
    const editor = `document.querySelector('[role="dialog"][aria-label="Scrape Settings"]')`
    assert.equal(await evaluate(dialog + ".querySelector('input')"), null)
    await evaluate(dialog + `.querySelector('[aria-haspopup="dialog"]').click()`)
    await waitFor(editor)
    assert.ok(await evaluate(editor + ".innerText.includes('copy-2.mp4')"))
    const save = `[...${editor}.querySelectorAll('button')].find(b=>b.textContent==='Save')`
    const inputCode = editor + `.querySelector('[aria-label="Specified code"]')`
    assert.ok(await evaluate(inputCode + '.disabled'))
    await evaluate(editor + `.querySelector('input[value="code"]').click()`)
    await waitFor('!' + inputCode + '.disabled')
    await evaluate(`{
      const input=${editor}.querySelector('[aria-label="Specified code"]')
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,'xyz-123')
      input.dispatchEvent(new Event('input',{bubbles:true}))
    }`)
    await evaluate(save + '.click()')
    await waitFor('!' + editor)
    assert.ok(await evaluate(dialog + ".innerText.includes('copy-2.mp4')"))
    assert.ok(await evaluate(dialog + ".innerText.includes('XYZ-123')"))
    assert.deepEqual(await evaluate('window.saved'), { mode: 'code', code: 'XYZ-123' })
    await evaluate(dialog + `.querySelector('[aria-haspopup="dialog"]').click()`)
    await waitFor(editor)
    await evaluate(editor + `.querySelector('input[value="skip"]').click()`)
    await command('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: 'Escape',
      code: 'Escape',
      windowsVirtualKeyCode: 27,
    })
    await waitFor('!' + editor)
    assert.ok(await evaluate(dialog + ".innerText.includes('XYZ-123')"))
  }
)

test(
  'saving settings preserves the result, manual scraping expires it until the next scrape',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    await waitFor('document.querySelector(\'aside button[aria-label="JAV codes"]\')')
    await evaluate(`{
      const original = window.fetch
      window.files = []
      window.posts = []
      window.reads = 0
      window.EventSource = class { constructor(){window.events=this} close(){} }
      window.fetch = async (input,init) => {
        const path = new URL(input,location.origin).pathname
        if(path==='/videos'){
          window.reads++
          return Response.json({items:[{id:9,location_id:2,filename:'current.mp4',directory:{id:1,path:'/videos'},tags:[],jav_scrape_override:window.savedCode||'',manual_scraped_at:window.manualTime||0}],total:1})
        }
        if(path==='/jav/scrape/videos/9/tasks')return Response.json(window.files)
        if(path==='/videos/9/jav-scrape' && init.method==='PATCH'){
          window.savedCode=JSON.parse(init.body).code
          return Response.json({jav_scrape_override:window.savedCode})
        }
        if(path==='/videos/9/jav-scrape/manual'){
          window.manualBody=JSON.parse(init.body)
          window.manualTime=Date.now()
          window.savedCode=':manual:ABC-002'
          return Response.json({id:9,location_id:2,filename:'current.mp4',tags:[],jav_scrape_override:window.savedCode,manual_scraped_at:window.manualTime})
        }
        if(path==='/videos/9/scrape' && init.method==='POST'){
          const body=JSON.parse(init.body)
          window.posts.push(body)
          window.files=[{id:42,location_id:2,filename:'current.mp4',status:'running',started:Date.now(),finished:0,steps:[{name:'cover',status:'running'}]}]
          return Response.json({id:42},{status:202})
        }
        if(path==='/jav/scrape/tasks/42')return Response.json(window.files[0])
        return original(input,init)
      }
      window.finish=(status)=>{Object.assign(window.files[0],{status,finished:Date.now(),steps:[{name:'cover',status}]});window.events.onmessage()}
      window.testStore.getState().loadVideos({force:true})
    }`)
    const settings = `document.querySelector('.video-card [aria-label="Video scrape"]')`
    await waitFor(settings)
    await evaluate(settings + '.click()')
    const dialog = `document.querySelector('[role="dialog"][aria-label="Video scrape"]')`
    const button = (text) =>
      `[...${dialog}.querySelectorAll('button')].find(b=>b.textContent==='${text}')`
    await waitFor(dialog + `?.textContent.includes('No scrape history yet')`)
    await evaluate(button('Scrape now') + '.click()')
    await waitFor(button('Download cover…') + '?.disabled')
    const finishedAt = dialog + ".querySelector('button[aria-expanded] time')"
    assert.equal(await evaluate(finishedAt), null)
    await evaluate("window.files[0].status='pending_cover'; window.events.onmessage()")
    await waitFor(button('Awaiting cover download…') + '?.disabled')
    await evaluate("window.files[0].status='pending_enrichment'; window.events.onmessage()")
    await waitFor(button('Awaiting enrichment…') + '?.disabled')
    await evaluate(
      "Object.assign(window.files[0],{status:'running',current:'series_studio'}); window.events.onmessage()"
    )
    await waitFor(button('Set series studio…') + '?.disabled')
    await waitFor(dialog + `.querySelector('ol')?.innerText.includes('Download cover')`)
    assert.deepEqual(await evaluate('window.posts[0]'), { location_id: 2 })
    await evaluate("window.finish('failed')")
    await waitFor(button('Scrape again'))
    await waitFor(dialog + ".innerText.includes('Incomplete steps include Download cover')")
    assert.ok(await evaluate(dialog + ".innerText.includes('Last scrape')"))
    assert.equal(
      await evaluate(finishedAt + '.dateTime'),
      await evaluate('new Date(window.files[0].finished).toISOString()')
    )
    await command('Emulation.setDeviceMetricsOverride', {
      width: 360,
      height: 720,
      deviceScaleFactor: 1,
      mobile: false,
    })
    assert.ok(
      await evaluate(
        `${finishedAt}.getBoundingClientRect().right <= ${dialog}.getBoundingClientRect().right`
      )
    )
    const editor = `document.querySelector('[role="dialog"][aria-label="Scrape Settings"]')`
    assert.equal(await evaluate(dialog + ".querySelector('input')"), null)
    await evaluate(dialog + `.querySelector('[aria-haspopup="dialog"]').click()`)
    await waitFor(editor)
    const save = `[...${editor}.querySelectorAll('button')].find(b=>b.textContent==='Save')`
    const inputCode = editor + `.querySelector('[aria-label="Specified code"]')`
    assert.ok(await evaluate(inputCode + '.disabled'))
    await evaluate(editor + `.querySelector('input[value="code"]').click()`)
    await waitFor('!' + inputCode + '.disabled')
    await evaluate(`{
      const input=${editor}.querySelector('[aria-label="Specified code"]')
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,'abc-002')
      input.dispatchEvent(new Event('input',{bubbles:true}))
    }`)
    assert.ok(await evaluate(save + '.getBoundingClientRect().bottom <= innerHeight'))
    assert.ok(await evaluate(editor + '.scrollWidth <= ' + editor + '.clientWidth'))
    await evaluate(save + '.click()')
    await waitFor('!' + editor)
    assert.equal(await evaluate('window.posts.length'), 1)
    assert.ok(await evaluate(dialog + ".innerText.includes('ABC-002')"))
    assert.ok(
      await evaluate(dialog + ".innerText.includes('Incomplete steps include Download cover')")
    )
    await evaluate(dialog + `.querySelector('[aria-haspopup="dialog"]').click()`)
    await waitFor(editor)
    await evaluate(editor + `.querySelector('input[value="manual"]').click()`)
    const manual = `[...${editor}.querySelectorAll('button')].find(b=>b.textContent==='Manual Scrape')`
    await waitFor(manual + '?.disabled')
    assert.equal(
      await evaluate(editor + ".innerText.includes('Link existing JAV directly')"),
      false
    )
    await evaluate(`{
      const setValue = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set
      for (const [type, value] of [['text','Example'],['date','2026-01-01'],['number','120']]) {
        const input = ${editor}.querySelector('input[required][type="'+type+'"]')
        setValue.call(input, value)
        input.dispatchEvent(new Event('input',{bubbles:true}))
      }
    }`)
    await waitFor(manual + '?.disabled === false')
    await evaluate(manual + '.click()')
    await waitFor('!' + editor)
    assert.equal(await evaluate('window.manualBody.code'), 'ABC-002')
    await waitFor(dialog + ".innerText.includes('automatic scrape is outdated')")
    assert.equal(await evaluate(dialog + ".querySelector('ol')"), null)
    assert.equal(await evaluate('window.posts.length'), 1)
    await evaluate(button('Scrape again') + '.click()')
    await waitFor(dialog + ".innerText.includes('Running')")
    assert.deepEqual(await evaluate('window.posts[1]'), { location_id: 2 })
    await evaluate(button('Close') + '.click()')
    await waitFor('!' + dialog)
    await evaluate("window.lastReads=window.reads;window.finish('success')")
    await waitFor('window.reads>window.lastReads')
    await evaluate(settings + '.click()')
    await waitFor(dialog + "?.innerText.includes('Scrape again')")
    await waitFor(dialog + `.querySelector('ol')?.innerText.includes('Download cover')`)
    assert.ok(await evaluate(dialog + ".innerText.includes('ABC-002')"))
  }
)

test(
  'finishing a rescrape refreshes the card without losing scroll or loaded waterfall pages',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: origin + '/tests/fixtures/app.html?view=video' })
    await waitFor('document.querySelector(\'aside button[aria-label="JAV codes"]\')')
    await evaluate(`{
      const original = window.fetch
      const videos = Array.from({length: 75}, (_, i) => ({
        id:i+1, location_id:i+1, filename:'clip-'+i+'.mp4', directory:{id:1,path:'/videos'}, tags:[]
      }))
      const task = {id:42,location_id:31,status:'failed',can_retry:false,finished:100,steps:[]}
      window.allowRetry = () => { task.can_retry=true; window.events.onmessage() }
      window.EventSource = class { constructor(){window.events=this} close(){} }
      window.fetch = async (input,init) => {
        const url = new URL(input,location.origin)
        if (url.pathname === '/videos') {
          const offset = Number(url.searchParams.get('offset'))
          const limit = Number(url.searchParams.get('limit'))
          if (task.status === 'success') await new Promise(resolve => { window.resumeRefresh = resolve })
          return Response.json({items:videos.slice(offset,offset+limit),total:videos.length})
        }
        if (url.pathname === '/jav/scrape/videos/31/tasks') return Response.json([task])
        if (url.pathname === '/jav/scrape/tasks/42') return Response.json(task)
        if (url.pathname === '/videos/31/scrape') {
          Object.assign(task,{status:'running',started:Date.now(),finished:0})
          return Response.json({id:42},{status:202})
        }
        return original(input,init)
      }
      window.completeScrape = () => {
        videos[30].jav = {code:'ABC-031'}
        Object.assign(task,{status:'success',finished:Date.now()})
        window.events.onmessage()
      }
      window.testStore.getState().loadVideos({force:true}); void 0
    }`)
    const cards = "document.querySelectorAll('.video-card')"
    await waitFor(cards + '.length === 25')
    await evaluate('window.testStore.getState().loadMoreVideos(); void 0')
    await waitFor(cards + '.length === 50')
    await evaluate(`{
      window.testStore.getState().setWaterfallModes(modes => ({...modes,video:true}))
      ${cards}[30].scrollIntoView({block:'center'})
    }`)
    await waitFor('window.scrollY > 500')
    const position = await evaluate('window.scrollY')
    await evaluate(cards + `[30].querySelector('[aria-label="Video scrape"]').click()`)
    const dialog = `document.querySelector('[role="dialog"][aria-label="Video scrape"]')`
    await waitFor(dialog + "?.innerText.includes('Scrape again')")
    const retry = `[...${dialog}.querySelectorAll('button')].find(b=>b.textContent==='Scrape again')`
    assert.equal(await evaluate(retry + '.disabled'), true)
    await evaluate('window.allowRetry()')
    await waitFor(retry + '?.disabled === false')
    await evaluate(retry + '.click()')
    await waitFor(dialog + ".innerText.includes('Running')")
    await evaluate(dialog + `.querySelector('[aria-label="Close video scrape"]').click()`)
    await waitFor('!' + dialog)
    await evaluate('window.completeScrape()')
    await waitFor('!!window.resumeRefresh')
    assert.equal(await evaluate(cards + '.length'), 50)
    assert.equal(await evaluate('window.scrollY'), position)
    await evaluate('window.resumeRefresh()')
    await waitFor(cards + "[30]?.innerText.includes('ABC-031')")
    assert.equal(await evaluate(cards + '.length'), 50)
    assert.equal(await evaluate('window.scrollY'), position)
  }
)
