/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import i18next from 'i18next'
import { describe, expect, it } from 'vitest'

import en from '@/i18n/locales/en.json'
import fr from '@/i18n/locales/fr.json'
import ja from '@/i18n/locales/ja.json'
import ko from '@/i18n/locales/ko.json'
import ru from '@/i18n/locales/ru.json'
import vi from '@/i18n/locales/vi.json'
import zhTW from '@/i18n/locales/zh-TW.json'
import zhCN from '@/i18n/locales/zh.json'

import { groupText } from '../group-text'

// The descriptions iskraapi.com sells its groups under (GET /api/pricing,
// usable_group), as CoreCodeAI/iskra's deploy/new-api/options.json writes them.
const ISKRA_DESCRIPTIONS = [
  'Собственный пул полноценных аккаунтов, высокий кэш, объём ограничен. Только для Claude Code (CLI и десктоп)',
  'Канал AWS Quick. Апстрим добавляет системный префикс Coding Assistant (~150K токенов), попадание в кэш около 80%. Подходит для коротких задач и диалогов',
  'DeepSeek: deepseek-v4.1-flash, deepseek-v4-pro и deepseek-flash',
  'GLM (Zhipu): glm-5.4, glm-5.3, glm-5.3-flash и glm-5.3-flashx',
  'GPT-6.2 / GPT-6.1 / GPT-6: Chat Completions и Responses, работает с Codex, CLI и SDK',
  'Генерация изображений GPT: 1K, 2K и 4K',
  'Полная линейка Codex со встроенным ultrafast без доплаты. Дистилляция запрещена',
  'Gemini 4 (neon / carbon / hydrogen) и Gemini 3.8 Flash. Рекомендуется в Claude Code; интерфейсов Codex / Responses лучше избегать — кэш почти не попадает',
  'Пул Grok: grok-4.5 / 4.6 / 4.7, совместим с интерфейсом OpenAI',
  'MiniMax: MiniMax-M4, minimax-m3 и MiniMax-M3.1-Flash; у minimax-m3 ввод свыше 512K токенов тарифицируется по длинному контексту',
  'Seedance: seedance-2.5-720p-fixed по фиксированной цене за вызов, seedance-2.5-480p и seedance-2.5-720p — посекундно',
  'WAN 3.0: до 10 изображений, 5 видео и 5 аудио в референсах, 2–30 секунд, тарификация посекундно',
  'Авто: группа подбирается по модели, доступны все группы',
  'Пул полноценных аккаунтов через каналы; кэш и скорость зависят от апстрима. Только для Claude Code',
  'Пул полноценных аккаунтов через каналы; кэш и скорость зависят от апстрима. Подключается из любого клиента',
]

const LOCALES = { en, fr, ja, ko, ru, vi, zhTW, zhCN }

async function reader(lng: keyof typeof LOCALES) {
  const instance = i18next.createInstance()
  await instance.init({
    lng,
    resources: { [lng]: LOCALES[lng] },
    nsSeparator: false,
    interpolation: { escapeValue: false },
  })
  return instance.t
}

describe('groupText', () => {
  it('shows a Russian reader the Iskra descriptions as stored', async () => {
    const t = await reader('ru')
    for (const text of ISKRA_DESCRIPTIONS) expect(groupText(t, text)).toBe(text)
  })

  it.each(['en', 'fr', 'ja', 'ko', 'vi', 'zhTW', 'zhCN'] as const)(
    'leaves no Iskra description in Russian for a %s reader',
    async (lng) => {
      const t = await reader(lng)
      const russian = ISKRA_DESCRIPTIONS.filter((text) =>
        /\p{Script=Cyrillic}/u.test(groupText(t, text))
      )
      expect(russian).toEqual([])
    }
  )

  it('returns an identifier unchanged', async () => {
    const t = await reader('zhCN')
    expect(groupText(t, 'default')).toBe('default')
  })
})
