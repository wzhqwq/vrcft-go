import {getLocale} from '../../../copy/index.svelte.js'

export function processingText(english: string, chinese: string): string {
  return getLocale() === 'zh-CN' ? chinese : english
}
