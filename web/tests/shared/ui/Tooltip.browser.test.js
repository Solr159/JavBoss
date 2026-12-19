import assert from 'node:assert/strict'
import test from 'node:test'
import { browserUnavailable, openBrowser } from '../../helpers/browser.js'

async function press(
  command,
  key,
  code = key,
  windowsVirtualKeyCode = key === 'Escape' ? 27 : key === 'Tab' ? 9 : 13,
  modifiers = 0
) {
  for (const type of ['keyDown', 'keyUp'])
    await command('Input.dispatchKeyEvent', {
      type,
      key,
      code,
      windowsVirtualKeyCode,
      modifiers,
      ...(key === 'Enter' && type === 'keyDown' ? { text: '\r', unmodifiedText: '\r' } : {}),
    })
}
async function pointAt(evaluate, command, selector, click = false) {
  const point = await evaluate(`(() => {
    const element = document.querySelector(${JSON.stringify(selector)});
    element.scrollIntoView({block:'center'});
    const rect = element.getBoundingClientRect();
    return {x:rect.x + rect.width / 2, y:rect.y + rect.height / 2};
  })()`)
  await command('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point })
  if (click)
    for (const type of ['mousePressed', 'mouseReleased'])
      await command('Input.dispatchMouseEvent', { type, ...point, button: 'left', clickCount: 1 })
}
async function assertNoTooltip(evaluate) {
  // Include MUI's focus enter timer and exit transition; a delayed reopen is also a failure.
  await evaluate('new Promise(resolve => setTimeout(resolve, 400))')
  assert.equal(await evaluate(`Boolean(document.querySelector('[role="tooltip"]'))`), false)
}

test(
  'tooltip entrance keeps the bubble and arrow at their final size and attached',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/tooltipFocus.html` })
    await waitFor(`document.querySelector('#editor-trigger')`)
    // Leave room above the trigger so Popper does not flip the requested top placement.
    await evaluate(`document.querySelector('main').style.padding = '150px'`)
    await evaluate(`window.tooltipAnimation = new Promise(resolve => {
      const samples = [];
      const started = performance.now();
      const sample = () => {
        const tooltip = document.querySelector('.MuiTooltip-tooltip');
        const arrow = document.querySelector('.MuiTooltip-arrow');
        if (tooltip && arrow) {
          const bubbleRect = tooltip.getBoundingClientRect();
          const arrowRect = arrow.getBoundingClientRect();
          samples.push({
            placement: tooltip.closest('[data-popper-placement]').dataset.popperPlacement,
            opacity: Number(getComputedStyle(tooltip).opacity),
            width: bubbleRect.width, height: bubbleRect.height,
            arrowWidth: arrowRect.width, arrowHeight: arrowRect.height,
            gap: arrowRect.top - bubbleRect.bottom
          });
        }
        if (performance.now() - started < 700) requestAnimationFrame(sample);
        else resolve(samples);
      };
      requestAnimationFrame(sample);
    }); undefined`)
    await pointAt(evaluate, command, '#editor-trigger')
    const samples = await evaluate('window.tooltipAnimation')
    const final = samples.at(-1)
    assert.ok(
      samples.some(({ opacity }) => opacity > 0 && opacity < 1),
      'entrance is animated'
    )
    assert.equal(final.opacity, 1, 'entrance completes')
    for (const sample of samples) {
      assert.equal(sample.placement, 'top')
      assert.ok(Math.abs(sample.gap) <= 0.5, 'arrow stays attached throughout entrance')
      for (const dimension of ['width', 'height', 'arrowWidth', 'arrowHeight']) {
        assert.ok(
          Math.abs(sample[dimension] - final[dimension]) <= 0.5,
          `${dimension} stays stable throughout entrance`
        )
      }
    }
  }
)

test(
  'empty titles discard hover state and clearing a visible title prevents stale reopening',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/tooltipFocus.html` })
    await waitFor(`document.querySelector('#dynamic-trigger')`)
    const setTitle = async (title) => {
      await evaluate(`{
        const select = document.querySelector('#tooltip-title');
        select.value = ${JSON.stringify(title)};
        select.dispatchEvent(new Event('change', {bubbles: true}));
      }`)
      await waitFor(`document.querySelector('#tooltip-title').value === ${JSON.stringify(title)}`)
    }

    await pointAt(evaluate, command, '#dynamic-trigger')
    await assertNoTooltip(evaluate)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
    await setTitle('Dynamic hint')
    await assertNoTooltip(evaluate)
    await pointAt(evaluate, command, '#dynamic-trigger')
    await waitFor(`document.querySelector('[role="tooltip"]')?.textContent === 'Dynamic hint'`)

    // Clear the title while hovered, then move away before restoring it.
    await setTitle('')
    await assertNoTooltip(evaluate)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
    await setTitle('Dynamic hint')
    await assertNoTooltip(evaluate)

    // MUI treats numeric zero as a valid title.
    await setTitle('0')
    await pointAt(evaluate, command, '#dynamic-trigger')
    await waitFor(`document.querySelector('[role="tooltip"]')?.textContent === '0'`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
    await assertNoTooltip(evaluate)
  }
)

test(
  'JAV edit uses a native title and restores focus after Escape',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', {
      url: `${origin}/tests/fixtures/javDetailNavigation.html?view=jav`,
    })
    await waitFor(`document.querySelector('[aria-label="Edit JAV"]')`)
    await pointAt(evaluate, command, '[aria-label="Edit JAV"]', true)
    await waitFor(`document.querySelector('[aria-label="Edit JAV info"]')`)
    await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
    await press(command, 'Escape')
    await waitFor(`!document.querySelector('[aria-label="Edit JAV info"]')`)
    assert.equal(await evaluate(`document.activeElement.getAttribute('aria-label')`), 'Edit JAV')
    await assertNoTooltip(evaluate)
    await pointAt(evaluate, command, '[aria-label="Edit JAV"]')
    assert.equal(
      await evaluate(`document.querySelector('[aria-label="Edit JAV"]').title`),
      'Edit JAV info'
    )
    await assertNoTooltip(evaluate)
    // The pointer may stay on the trigger while the overlay opens and closes.
    await pointAt(evaluate, command, '[aria-label="Edit JAV"]', true)
    await waitFor(`document.querySelector('[aria-label="Edit JAV info"]')`)
    await press(command, 'Escape')
    await waitFor(`!document.querySelector('[aria-label="Edit JAV info"]')`)
    await assertNoTooltip(evaluate)
  }
)

for (const [trigger, overlay] of [
  ['#editor-trigger', '[aria-label="Editor"]'],
  ['#menu-trigger', '[role="menu"]'],
]) {
  test(
    `${trigger} keeps restored focus silent and supports fresh keyboard and pointer navigation`,
    { skip: browserUnavailable, timeout: 60000 },
    async (t) => {
      const { origin, command, evaluate, waitFor } = await openBrowser(t)
      await command('Page.navigate', { url: `${origin}/tests/fixtures/tooltipFocus.html` })
      await waitFor(`document.querySelector('${trigger}')`)
      await pointAt(evaluate, command, trigger, true)
      await waitFor(`document.querySelector('${overlay}')`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
      await press(command, 'Escape')
      await waitFor(`!document.querySelector('${overlay}')`)
      assert.equal(await evaluate(`document.activeElement.id`), trigger.slice(1))
      await assertNoTooltip(evaluate)
      // Tab away, then Shift+Tab back: keyboard users still get the tooltip.
      await press(command, 'Tab')
      await press(command, 'Tab', 'Tab', 9, 8)
      await waitFor(`document.querySelector('[role="tooltip"]')`)
      assert.equal(await evaluate(`document.activeElement.id`), trigger.slice(1))
      await press(command, 'Enter')
      await waitFor(`document.querySelector('${overlay}')`)
      await press(command, 'Escape')
      await waitFor(`!document.querySelector('${overlay}')`)
      await assertNoTooltip(evaluate)
      await pointAt(evaluate, command, trigger)
      await waitFor(`document.querySelector('[role="tooltip"]')`)
    }
  )
}

test(
  'video edit popover and scrape dialog do not reshow trigger tooltips on Escape',
  { skip: browserUnavailable, timeout: 60000 },
  async (t) => {
    const { origin, command, evaluate, waitFor } = await openBrowser(t)
    await command('Page.navigate', { url: `${origin}/tests/fixtures/app.html?view=video` })
    await waitFor(
      `window.testStore && document.querySelector('aside') && window.requests.some(request => request.url.startsWith('/videos?')) && !window.testStore.getState().loading`
    )
    await evaluate(
      `window.testStore.setState({videos:[{id:1,location_id:1,filename:'test.mp4',path:'test.mp4',tags:[]}],total:1})`
    )
    await waitFor(`document.querySelector('.video-card')`)
    for (const [label, overlay] of [
      ['Edit video', '.MuiPopover-root'],
      ['Video scrape', '[role="dialog"][aria-label="Video scrape"]'],
    ]) {
      await pointAt(evaluate, command, `[aria-label="${label}"]`, true)
      await waitFor(`document.querySelector('${overlay}')`)
      await command('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 })
      await press(command, 'Escape')
      await waitFor(`!document.querySelector('${overlay}')`)
      assert.equal(await evaluate(`document.activeElement.getAttribute('aria-label')`), label)
      await assertNoTooltip(evaluate)
    }
  }
)
