import { test, expect } from '@playwright/test'

// Authored but not executed in this environment (no command execution available).
// Run with: npm ci && npx playwright install && npm run test:e2e

test('demo mode shows banner and labeled demo data without login', async ({ page }) => {
  await page.goto('/?demo=1')
  await expect(page.getByRole('note')).toContainText('Demonstration mode')
  await expect(page.getByText('Mtoni base')).toBeVisible()
})

test('real mode redirects unauthenticated visitors to login', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/\/login/)
  await expect(page.getByRole('heading', { name: 'Sign in to this node' })).toBeVisible()
})

test('library search filters the demo collection', async ({ page }) => {
  await page.goto('/#/library?demo=1')
  await page.goto('/library?demo=1')
  await page.getByPlaceholder('Search title, description, tags…').fill('water')
  await expect(page.getByText('Water care for small communities')).toBeVisible()
})
