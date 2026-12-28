import {expect, test} from '@playwright/test'
import {installWailsMocks, viewports} from './fixtures'

async function expectNoHorizontalOverflow(page: import('@playwright/test').Page) {
  await expect.poll(() => page.evaluate(() => {
    const app = document.querySelector('[data-testid="app-shell"]')
    const regions = [...document.querySelectorAll('main, main section')]
    return document.documentElement.scrollWidth <= document.documentElement.clientWidth
      && (app === null || app.scrollWidth <= app.clientWidth)
      && regions.every((region) => region.scrollWidth <= region.clientWidth)
  })).toBe(true)
}

for (const viewport of viewports) {
  test(`keeps overview usable at ${viewport.width}x${viewport.height}`, async ({page}) => {
    await page.setViewportSize(viewport)
    await installWailsMocks(page)
    await page.goto('/')
    const navigation = page.locator('nav[aria-label="主导航"]')
    const title = page.getByRole('heading', {name: '概览', exact: true})
    await expect(navigation).toHaveCount(1)
    await expect(navigation).toBeVisible()
    await expect(title).toBeVisible()
    const navBox = await navigation.boundingBox()
    const titleBox = await title.boundingBox()
    expect((navBox?.y ?? 0) + (navBox?.height ?? 0)).toBeLessThanOrEqual(titleBox?.y ?? 0)

    const avatar = page.locator('section[aria-labelledby="avatar-drive-title"]')
    const plugins = page.locator('section[aria-labelledby="plugin-overview-title"]')
    const [avatarBox, pluginBox] = await Promise.all([avatar.boundingBox(), plugins.boundingBox()])
    if (viewport.width >= 1024) {
      expect(Math.abs(avatarBox!.y - pluginBox!.y)).toBeLessThan(1)
      expect(pluginBox!.x).toBeGreaterThan(avatarBox!.x + avatarBox!.width)
    } else {
      expect(pluginBox!.y).toBeGreaterThan(avatarBox!.y)
    }
    await expectNoHorizontalOverflow(page)

    await page.getByRole('button', {name: '查看参数列表'}).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog).toBeVisible()
    const dialogBox = await dialog.boundingBox()
    expect(dialogBox!.x).toBeGreaterThanOrEqual(0)
    expect(dialogBox!.x + dialogBox!.width).toBeLessThanOrEqual(viewport.width)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expectNoHorizontalOverflow(page)
  })
}

test('plugin cards wrap horizontally and stack at full width in narrow windows', async ({page}) => {
  await page.setViewportSize({width: 1440, height: 900})
  await installWailsMocks(page)
  await page.goto('/')
  await page.getByRole('button', {name: '插件', exact: true}).click()
  const cards = page.locator('main article')
  await expect(cards.first()).toBeVisible()
  const layout = () => cards.evaluateAll(items => items.map(item => {
    const {width, x, y} = item.getBoundingClientRect()
    const list = item.parentElement!
    return {width, x, y, max: getComputedStyle(item).maxWidth, listWidth: list.clientWidth,
      display: getComputedStyle(list).display, direction: getComputedStyle(list).flexDirection}
  }))
  const wide = await layout()
  expect(wide[0]).toMatchObject({display: 'flex', direction: 'row'})
  expect(wide[0].max).not.toBe('none')
  expect(wide[1].y).toBe(wide[0].y)
  expect(wide[1].x).toBeGreaterThan(wide[0].x)
  await page.setViewportSize({width: 660, height: 800})
  const narrow = await layout()
  expect(narrow[0]).toMatchObject({direction: 'column', max: 'none'})
  expect(Math.abs(narrow[0].width - narrow[0].listWidth)).toBeLessThan(1)
  expect(narrow[1].y).toBeGreaterThan(narrow[0].y)
  await cards.first().getByRole('button', {name: '详情与管理'}).click()
  await expect(cards.first().getByText('重启次数')).toBeVisible()
  // The sticky page header extends into the page gutter. Check the list itself.
  expect(await cards.first().evaluate(card => {
    const list = card.parentElement!
    return list.scrollWidth <= list.clientWidth
      && list.getBoundingClientRect().right <= document.documentElement.clientWidth
      && document.documentElement.scrollWidth <= document.documentElement.clientWidth
  })).toBe(true)
})
