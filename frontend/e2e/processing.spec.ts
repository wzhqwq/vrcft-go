import {expect, test} from '@playwright/test'
import {calls, installWailsMocks} from './fixtures'

test('Processing keeps a dirty draft on the page and saves only Processing before leaving', async ({page}) => {
  await installWailsMocks(page)
  await page.goto('/')
  await page.getByRole('button', {name: '处理', exact: true}).click()
  await page.getByRole('spinbutton', {name: /活跃通道过期时长（毫秒）/}).fill('1200')
  await expect(page.getByText('预览使用未保存的更改；实际输出仍使用上次保存的设置。')).toBeVisible()
  await page.getByRole('button', {name: '概览', exact: true}).click()
  await expect(page.getByRole('heading', {name: '离开处理页面？'})).toBeVisible()
  await page.getByRole('button', {name: '继续编辑'}).click()
  await expect(page.getByRole('heading', {name: '处理', exact: true})).toBeVisible()
  await page.getByRole('button', {name: '概览', exact: true}).click()
  await page.getByRole('button', {name: '保存并离开'}).click()
  await expect(page.getByRole('heading', {name: '概览', exact: true})).toBeVisible()
  const recorded = await calls(page)
  expect(recorded.filter(call => call[0] === 'SettingsAPI.SaveProcessing')).toHaveLength(1)
  expect(recorded.filter(call => call[0] === 'SettingsAPI.Save')).toHaveLength(0)
})

for (const width of [640, 1024]) {
  test(`Processing overview lays out side columns and an X/Y plot at ${width}px`, async ({page}) => {
    await page.setViewportSize({width, height: 480})
    await installWailsMocks(page)
    await page.goto('/')
    await page.getByRole('button', {name: '处理', exact: true}).click()
    await page.getByRole('tab', {name: '数据概览'}).click()
    const left = page.getByRole('region', {name: '左侧'})
    const right = page.getByRole('region', {name: '右侧'})
    const unpaired = page.getByRole('region', {name: '无侧别'})
    await expect(left.getByLabel('Left Gaze X/Y plot')).toBeVisible()
    await expect(right).toContainText('Right Openness')
    await expect(unpaired).toContainText('Jaw Open')
    const [l, r, u] = await Promise.all([left.boundingBox(), right.boundingBox(), unpaired.boundingBox()])
    if (width === 640) {
      expect(r!.y).toBeGreaterThan(l!.y)
      expect(u!.y).toBeGreaterThan(r!.y)
    } else {
      expect(r!.x).toBeGreaterThan(l!.x)
      expect(u!.y).toBeGreaterThan(l!.y)
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
  })
}
