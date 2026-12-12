import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { describe, expect, it } from 'vitest'

const SRC = join(__dirname, '..')

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) return name === '__tests__' ? [] : sourceFiles(path)
    return /\.tsx?$/.test(name) && !/\.(test|spec)\.tsx?$/.test(name) ? [path] : []
  })
}

function importsOf(file: string): string[] {
  const text = readFileSync(file, 'utf8')
  const pattern =
    /^\s*(?:import|export)\b[^'"]*?['"]([^'"]+)['"]|import\(\s*['"]([^'"]+)['"]\s*\)/gm
  return [...text.matchAll(pattern)].map((m) => m[1] ?? m[2])
}

const rules = [
  { from: 'domain', forbidden: /(^|\/)(utils\/api|hooks|components)(\/|$)|^\.\.\/utils\/|^react/ },
  { from: 'components', forbidden: /(^|\/)utils\/api$/ },
  { from: 'utils/sortUsers.ts', forbidden: /(^|\/)api$/ },
  { from: 'utils/sortComments.ts', forbidden: /(^|\/)api$/ },
  { from: 'utils/countVotes.ts', forbidden: /(^|\/)api$/ },
  { from: 'utils/decideUsers.ts', forbidden: /(^|\/)api$/ },
]

describe('層の依存の向き', () => {
  const files = sourceFiles(SRC)
  for (const rule of rules) {
    it(`${rule.from} が、禁止した場所の file を読み込まない`, () => {
      const violations = files
        .filter((f) => relative(SRC, f).startsWith(rule.from))
        .flatMap((f) =>
          importsOf(f)
            .filter((i) => rule.forbidden.test(i))
            .map((i) => `${relative(SRC, f)} -> ${i}`),
        )
      expect(violations).toEqual([])
    })
  }
})
