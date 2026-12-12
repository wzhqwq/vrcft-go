import {expect, test} from '@playwright/test';
import {installWailsMocks} from './fixtures';

test.beforeEach(async ({page}) => {
  await page.setViewportSize({width: 640, height: 480});
  await installWailsMocks(page);
  await page.goto('/');
  await page.getByRole('button', {name: '设置', exact: true}).click();
});

test('development path preserves continuous text, focus, and surviving row ID', async ({page}) => {
    const label = '开发目录 0';
    const field = page.getByRole('textbox', {name: label, exact: true});
    const original = await field.inputValue();
    const id = await field.getAttribute('id');
    await field.focus();
    await field.press('End');
    const suffix = 'XYZ';
    await page.keyboard.type(suffix, {delay: 25});
    await expect(field).toHaveValue(original + suffix);
    await expect(field).toBeFocused();
    await expect(field).toHaveAttribute('id', id!);
    const add = '添加开发目录';
    const secondLabel = '开发目录 1';
    await page.getByRole('button', {name: add, exact: true}).click();
    const second = page.getByRole('textbox', {name: secondLabel, exact: true});
    await second.fill('second');
    const secondId = await second.getAttribute('id');
    const remove = '删除开发目录 0';
    await page.getByRole('button', {name: remove, exact: true}).click();
    await expect(page.getByRole('textbox', {name: label, exact: true})).toHaveAttribute('id', secondId!);
});

test('initial Go default mutualExclusion null still exposes an editable Processing page', async ({page}) => {
  await page.addInitScript(() => {
    const get = window.go.main.SettingsAPI.Get;
    window.go.main.SettingsAPI.Get = async () => {
      const result = await get();
      result.settings.processing.mutualExclusion = null;
      return result;
    };
    const getProcessing = window.go.main.SettingsAPI.GetProcessing;
    window.go.main.SettingsAPI.GetProcessing = async () => {
      const result = await getProcessing();
      result.processing.mutualExclusion = null;
      return result;
    };
  });
  await page.reload();
  await page.getByRole('button', {name: '设置', exact: true}).click();
  await expect(page.getByRole('textbox', {name: 'Avatar OSC 根目录'})).toBeEditable();
  await page.getByRole('button', {name: '处理', exact: true}).click();
  await page.getByRole('tab', {name: '互斥组', exact: true}).click();
  await page.getByRole('button', {name: '添加互斥组', exact: true}).click();
  await expect(page.getByRole('group', {name: '互斥组 1'})).toBeVisible();
});
