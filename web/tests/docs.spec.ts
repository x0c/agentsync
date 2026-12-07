import { expect, test } from '@playwright/test'

const inspectResponse = {
  configRoot: '/isolated/agentsync',
  displayConfigRoot: '~/.config/agentsync',
  mcpIndexTokensPerServer: 350,
  version: 'test-dev',
  sourcePath: '/isolated/agentsync/AGENTS.md',
  sourceExists: true,
  sourceBytes: 31,
  sourceTokens: 5,
  watch: { platform: 'test', installed: false, running: false, detail: '' },
  runtimes: [],
  skills: [],
  mcpServers: [],
  policy: {
    version: 1,
    mcp: { default: 'allow', targets: {} },
    skills: { default: 'allow', targets: {} },
  },
  backups: [],
  mergeDrafts: [],
}

test('Docs and Graph render when the document graph has no edges', async ({ page }) => {
  const pageErrors: string[] = []
  page.on('pageerror', (error) => pageErrors.push(error.message))

  await page.route('**/api/inspect*', (route) => route.fulfill({ json: inspectResponse }))
  await page.route('**/api/events', (route) => route.fulfill({ status: 204 }))
  await page.route('**/api/docs', (route) =>
    route.fulfill({
      json: {
        files: [
          { path: 'AGENTS.md', name: 'AGENTS.md', category: 'global', size: 31, modTime: '2026-01-01T00:00:00Z' },
        ],
      },
    }),
  )
  await page.route('**/api/docs/file?path=AGENTS.md', (route) =>
    route.fulfill({
      json: {
        path: 'AGENTS.md',
        content: '# Global Rules\n\nThis document has no local links.\n',
        bytes: 55,
        modTime: '2026-01-01T00:00:00Z',
      },
    }),
  )
  await page.route('**/api/docs/graph', (route) =>
    route.fulfill({
      json: {
        nodes: [
          { id: 'AGENTS.md', label: 'AGENTS', kind: 'root', size: 55, inDegree: 0, outDegree: 0, orphan: false },
        ],
        edges: null,
        stats: { totalDocs: 1, totalEdges: 0, orphanCount: 0, brokenCount: 0 },
      },
    }),
  )

  await page.goto('/')
  await page.getByRole('button', { name: 'Docs', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Global Rules' })).toBeVisible()
  await expect(page.getByPlaceholder('Filter docs...')).toBeVisible()
  expect(pageErrors).toEqual([])

  await page.getByRole('button', { name: 'Graph', exact: true }).click()
  await expect(page.getByText('Document Knowledge Graph')).toBeVisible()
  await expect(page.getByText('· 1 docs · 0 links')).toBeVisible()
  expect(pageErrors).toEqual([])
})
