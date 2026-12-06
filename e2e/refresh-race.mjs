// A navigation that lands while the app is refreshing its token must not sign
// the person out. The server rotates the refresh cookie and the CSRF token
// before it answers, so a cancelled answer leaves the browser holding the pair
// the server has just replaced; that pair is honoured once, inside a short
// grace window, and the session carries on.
//
//   DEMO_PASSWORD=...  E2E_BASE_URL=http://localhost:8121  node e2e/refresh-race.mjs
//   E2E_SHOTS=<folder> keeps the screenshots (default e2e/shots/refresh-race)
import { launch, reporter, sleep } from './cdp.mjs'
import { join, dirname } from 'node:path'
import { mkdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const shots = process.env.E2E_SHOTS || join(here, 'shots', 'refresh-race')
mkdirSync(shots, { recursive: true })
const pw = process.env.DEMO_PASSWORD
const base = process.env.E2E_BASE_URL || 'http://localhost:8121'
const r = reporter(), check = r.check
if (!pw) {
  console.error('set DEMO_PASSWORD to the demo school password')
  process.exit(2)
}
const b = await launch({ base, shots })
const admin = 'demo.admin@demo.flybirds.test'

// The pair the browser holds: the refresh cookie (http-only, so only the
// browser itself can read it) and the CSRF cookie that travels with it.
async function pair() {
  const { cookies } = await b.send('Network.getCookies', { urls: [base + '/'] })
  const wanted = cookies.filter(c => c.name === 'flybirds_refresh' || c.name === 'flybirds_csrf')
  return wanted.map(c => ({ name: c.name, value: c.value, domain: c.domain, path: c.path, httpOnly: c.httpOnly, secure: c.secure, sameSite: c.sameSite }))
}

// Put a pair back, which is what a person is left holding when the answer
// carrying its replacement never arrived.
async function restore(saved) {
  for (const cookie of saved) await b.send('Network.setCookie', { url: base + '/', ...cookie })
}

const signedIn = async () => {
  await b.waitFor('document.readyState === "complete"')
  return b.waitFor(`!!document.querySelector('main') && !/Sign in|সাইন ইন/.test((document.querySelector('main') || {}).innerText || '')`, 15000)
}

try {
  // ---------------------------------------------------------------------
  // 1. Signed in, on a real page.
  await b.login(admin, pw)
  await b.go('/dashboard')
  check('the administrator is signed in', await signedIn())

  // ---------------------------------------------------------------------
  // 2. The bug as it happens: a refresh in flight when the page navigates.
  //    The request is started and the navigation ordered immediately, which
  //    is what cancels the answer that carries the new pair.
  await b.evaluate(`(() => {
    const csrf = decodeURIComponent((document.cookie.match(/flybirds_csrf=([^;]+)/) || [])[1] || '')
    window.__racePending = fetch('/api/auth/refresh', { method: 'POST', headers: { 'X-CSRF-Token': csrf } }).catch(() => null)
    return true
  })()`)
  await b.send('Page.navigate', { url: base + '/admin/users' })
  await sleep(400)
  check('a refresh caught by a navigation leaves the person signed in', await signedIn())
  const users = await b.api('/users?page=1&page_size=1')
  check('and the app can still call the API', users.status === 200, `status ${users.status}`)
  await b.shot('01-after-navigation-during-refresh')

  // ---------------------------------------------------------------------
  // 3. The same thing deterministically: the server rotates, and the browser
  //    is left with exactly the superseded pair. Nothing here is a copied
  //    token — it is the only pair the person has.
  await b.go('/dashboard')
  await signedIn()
  const superseded = await pair()
  check('the pair the browser holds was read', superseded.length === 2, superseded.map(c => c.name).join(', '))
  const rotated = await b.evaluate(`(async () => {
    const csrf = decodeURIComponent((document.cookie.match(/flybirds_csrf=([^;]+)/) || [])[1] || '')
    const res = await fetch('/api/auth/refresh', { method: 'POST', headers: { 'X-CSRF-Token': csrf } })
    return res.status
  })()`)
  check('the server rotated the pair', rotated === 200, `status ${rotated}`)
  const current = await pair()
  check('the browser was given a different pair', current.some(c => superseded.find(s => s.name === c.name).value !== c.value))

  await restore(superseded)
  await b.go('/admin/users')
  check('the superseded pair still signs the person in', await signedIn())
  const again = await b.api('/users?page=1&page_size=1')
  check('and the API answers for it', again.status === 200, `status ${again.status}`)
  await b.shot('02-recovered-from-a-cancelled-refresh')

  // ---------------------------------------------------------------------
  // 4. Once, and only once: the same superseded pair presented a second time
  //    is a copied token, and the session goes.
  await restore(superseded)
  const replay = await b.evaluate(`(async () => {
    const csrf = ${JSON.stringify(superseded.find(c => c.name === 'flybirds_csrf').value)}
    const res = await fetch('/api/auth/refresh', { method: 'POST', headers: { 'X-CSRF-Token': decodeURIComponent(csrf) } })
    return res.status
  })()`)
  check('presenting it a second time is refused', replay === 401, `status ${replay}`)
  await b.go('/dashboard')
  const out = await b.waitFor(`/Sign in|সাইন ইন/.test(document.body.innerText)`, 15000)
  check('the session is ended, as a copied token must end it', out)
  await b.shot('03-replay-ends-the-session')

  // ---------------------------------------------------------------------
  // 5. And the person can sign in again afterwards.
  await b.login(admin, pw)
  await b.go('/dashboard')
  check('signing in again works', await signedIn())

  // Two answers in this run are meant to fail: the sign-in page asks whether
  // one-click sign-in exists, which is 404 unless it is switched on, and step
  // 4 presents a copied token on purpose, which is 401. Anything else would
  // be a real error.
  const unexpected = b.consoleErrors.filter(line => !/status of (401|404)/.test(line))
  check('no unexpected console errors across the run', unexpected.length === 0,
    unexpected.join(' | ') || `${b.consoleErrors.length} expected 401/404 answers`)
} catch (error) {
  check('the run completed', false, String(error && error.message || error))
} finally {
  r.save(join(shots, 'results.json'))
  await b.close()
}
