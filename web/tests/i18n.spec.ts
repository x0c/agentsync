import { expect, test } from '@playwright/test'
import { zh } from '../src/i18n/zh'

const FORBIDDEN_SKILL_TRANSLATION = '\u6280\u80fd'
const ZH_NAV_SKILL_MCP = 'Skill \u4e0e MCP'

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
  runtimes: [
    {
      name: 'codex',
      label: 'Codex',
      installed: true,
      instructionTokens: 5,
      overlayTokens: 0,
      repoTokens: 0,
      skillsCount: 1,
      skillsIndexTokens: 24,
      mcpCount: 0,
      mcpIndexTokens: 0,
      effectiveInstructions: [],
      effectiveSkills: ['demo-skill'],
      effectiveMcp: [],
      needsAttention: false,
    },
  ],
  skills: [
    {
      name: 'demo-skill',
      description: 'Demo skill for i18n verification',
      indexTokens: 24,
      fullBytes: 120,
      files: ['SKILL.md'],
      enabledRuntimes: ['codex'],
    },
  ],
  mcpServers: [],
  policy: {
    version: 1,
    mcp: { default: 'allow', targets: {} },
    skills: { default: 'allow', targets: {} },
  },
  backups: [],
  mergeDrafts: [],
}

test('Chinese localization keeps Skill in English and never uses the mistranslated Chinese noun', async ({ page }) => {
  for (const [key, value] of Object.entries(zh)) {
    expect(value, `zh[${key}] must not contain the Chinese mistranslation for Skill`).not.toContain(
      FORBIDDEN_SKILL_TRANSLATION,
    )
  }

  await page.addInitScript(() => {
    window.localStorage.setItem('agentsync-locale', 'zh')
  })
  await page.route('**/api/inspect*', (route) => route.fulfill({ json: inspectResponse }))
  await page.route('**/api/events', (route) => route.fulfill({ status: 204 }))

  await page.goto('/')
  const navBtn = page.getByRole('button', { name: ZH_NAV_SKILL_MCP, exact: true })
  await expect(navBtn).toBeVisible()
  await expect(page.locator('body')).not.toContainText(FORBIDDEN_SKILL_TRANSLATION)

  await navBtn.click()
  await expect(page.getByRole('tab', { name: 'Skill (1)', exact: true })).toBeVisible()
  await expect(page.locator('body')).not.toContainText(FORBIDDEN_SKILL_TRANSLATION)
})
