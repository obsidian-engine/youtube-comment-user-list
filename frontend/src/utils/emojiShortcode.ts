export type MessagePart = { type: 'text'; text: string } | { type: 'emoji'; name: string }

// YouTube の API は、YouTube 独自の絵文字とメンバー限定の絵文字を画像ではなく `:face-blue-smiling:` や
// `:_kusaa:` の文字で返す。画像の URL は返らないので、名前だけを取り出して画面で区別して表示する。
// 名前は英字か `_` で始まるものに限定し、「10:30:」のような時刻の数字を絵文字と誤って判定しないようにする
const SHORTCODE = /:(_?[A-Za-z][A-Za-z0-9_-]*):/g

export function splitEmojiShortcodes(message: string): MessagePart[] {
  const parts: MessagePart[] = []
  let last = 0
  for (const m of message.matchAll(SHORTCODE)) {
    const start = m.index ?? 0
    if (start > last) parts.push({ type: 'text', text: message.slice(last, start) })
    parts.push({ type: 'emoji', name: m[1].replace(/^_/, '') })
    last = start + m[0].length
  }
  if (last < message.length) parts.push({ type: 'text', text: message.slice(last) })
  return parts
}
