import { describe, expect, it } from 'vitest'
import { splitEmojiShortcodes } from './emojiShortcode'

describe('splitEmojiShortcodes', () => {
  it('絵文字の記法が無い本文は、そのまま 1 つの文字として返す', () => {
    expect(splitEmojiShortcodes('こんばんは😱')).toEqual([{ type: 'text', text: 'こんばんは😱' }])
  })

  it('YouTube 独自の絵文字を、前後の文字と分けて名前で返す', () => {
    expect(splitEmojiShortcodes('ウマいこと言わないと:face-red-droopy-eyes:!')).toEqual([
      { type: 'text', text: 'ウマいこと言わないと' },
      { type: 'emoji', name: 'face-red-droopy-eyes' },
      { type: 'text', text: '!' },
    ])
  })

  it('メンバー限定の絵文字は先頭の _ を除いた名前で返し、連続しても 1 つずつ分ける', () => {
    expect(splitEmojiShortcodes(':_kusaa::_kusaa:')).toEqual([
      { type: 'emoji', name: 'kusaa' },
      { type: 'emoji', name: 'kusaa' },
    ])
  })

  it('時刻の数字は絵文字として扱わない', () => {
    expect(splitEmojiShortcodes('開始は 20:30:00 です')).toEqual([
      { type: 'text', text: '開始は 20:30:00 です' },
    ])
  })
})
