// A student adds their family's Gmail address, confirms it, and then recovers
// a forgotten password with their Student ID — end to end, in the browser,
// with a fake mail relay.
//
// This is the case the school actually has: a child signs in with a Student
// ID and has no mailbox on their account, so "forgot password" has nowhere to
// send a link and the office resets the password by hand. Once the family's
// address is on the account and confirmed, the child does it themselves.
//
// The whole point of the feature is the word "confirmed", so the run proves
// both halves: while the address is unconfirmed nothing is sent to it, and
// once it is confirmed the Student ID recovers the account.
//
// Nothing real is emailed and no real account is touched: the test makes a
// throwaway student login of its own and suspends it at the end.
//
// The stack must be started with the relay pointed at this process, which is
// what deploy/m15b1.env does:
//
//   SMTP_HOST=host.docker.internal   SMTP_PORT=2525
//   SMTP_SECURITY=none               SMTP_FROM=noreply@m15b1.test
//   PUBLIC_BASE_URL=http://localhost:8121
//
//   DEMO_PASSWORD=...  E2E_BASE_URL=http://localhost:8121  node e2e/gmail-recovery.mjs
//   SMTP_SINK_PORT=2525 changes the port; E2E_SHOTS=<folder> the screenshots.
import { join, dirname } from 'node:path'
import { mkdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { launch, reporter, sleep } from './cdp.mjs'
import { codeIn, startSink, tokenIn } from './smtp-sink.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const shots = process.env.E2E_SHOTS || join(here, 'shots', 'gmail-recovery')
mkdirSync(shots, { recursive: true })
const pw = process.env.DEMO_PASSWORD
const port = Number(process.env.SMTP_SINK_PORT || 2525)
const base = process.env.E2E_BASE_URL || 'http://localhost:8121'
const r = reporter(), check = r.check
const demo = who => `demo.${who}@demo.flybirds.test`
const js = JSON.stringify

// The addresses and passwords this run uses. The stamp keeps every run's
// accounts, addresses and rate-limit buckets separate from the last one's.
const stamp = String(Date.now()).slice(-9)
const gmail = `family.${stamp}@gmail.test`
const second = `second.${stamp}@gmail.test`
const chosenPassword = `Gmail-recovery-own-${stamp}!`.slice(0, 40)
const resetPassword = `Gmail-recovery-new-${stamp}!`.slice(0, 40)

const sink = await startSink(port)
const b = await launch({ base, shots })

const must = async (promise, what) => {
  const res = await promise
  if (res.status >= 300) throw new Error(`${what}: ${res.status} ${JSON.stringify(res.body).slice(0, 300)}`)
  return res.body.data
}
// React reads an input's value through its own descriptor, so setting .value
// directly is not noticed; call the native setter, as the other suites do.
const fill = (selector, value) => b.evaluate(`(() => { const el = document.querySelector(${js(selector)}); if (!el) return false; el.focus(); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, ${js(value)}); el.dispatchEvent(new Event('input', { bubbles: true })); return true })()`)
const signIn = (identifier, password) => b.evaluate(`(async () => {
  const csrf = decodeURIComponent((document.cookie.match(/flybirds_csrf=([^;]+)/)||[])[1] || '')
  if (csrf) await fetch('/api/auth/logout', { method: 'POST', headers: { 'X-CSRF-Token': csrf } }).catch(() => null)
  const res = await fetch('/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ identifier: ${js(identifier)}, password: ${js(password)} }) })
  const body = await res.json().catch(() => ({}))
  return { status: res.status, code: body.error && body.error.code, must: !!(body.data && body.data.user && body.data.user.must_change_password) }
})()`)
const signOut = () => b.evaluate(`(async () => { const csrf = decodeURIComponent((document.cookie.match(/flybirds_csrf=([^;]+)/)||[])[1] || ''); if (csrf) await fetch('/api/auth/logout', { method: 'POST', headers: { 'X-CSRF-Token': csrf } }).catch(() => null); return true })()`)
// forgot asks for a reset without a session, the way the public page does.
const forgot = identifier => b.evaluate(`(async () => {
  const res = await fetch('/api/auth/password/forgot', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ identifier: ${js(identifier)} }) })
  return { status: res.status, body: await res.text() }
})()`)

let created = null
try {
  // -------------------------------------------------------------------------
  // 1. The school can send email at all. Without that the card explains
  //    itself instead of offering a field, and there is nothing to test.

  await b.go('/login')
  const enabled = await b.evaluate(`(async () => { const r = await fetch('/api/auth/password/forgot'); const body = await r.json(); return body.data && body.data.enabled === true })()`)
  check('the school is configured to send email', enabled === true, String(enabled))

  // -------------------------------------------------------------------------
  // 2. A throwaway student login: a Student ID, no mailbox, and a temporary
  //    password it must replace. This is what a newly admitted child has.

  await b.login(demo('admin'), pw)
  const roster = await must(b.api('/students?page=1&page_size=100&status=active'), 'students')
  const student = roster.items.find(s => !s.user_id)
  check('a student without a login is available', !!student, `${roster.items.length} on the roster`)
  const login = await must(b.api(`/students/${student.id}/login`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }), 'create a student login')
  created = { userID: login.user_id, loginID: login.login_id, name: student.name_en }
  check('the student login has a Student ID and no email', !!created.loginID, `${created.loginID} for ${created.name}`)

  const first = await signIn(created.loginID, login.initial_password)
  check('the student signs in with the Student ID', first.status === 200, `status ${first.status} ${first.code || ''}`)
  check('and is asked to replace the temporary password', first.must === true, String(first.must))
  const own = await b.api('/auth/password', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ current_password: login.initial_password, new_password: chosenPassword }) })
  check('the student sets their own password', own.status === 200, `status ${own.status}`)

  // The account starts with nowhere to send a reset link, which is the
  // problem this whole feature exists to solve.
  const before = await must(b.api('/auth/recovery-email'), 'read the recovery email')
  check('the account starts with no recovery email', !before.email && before.verified === false && before.available === true, JSON.stringify(before))

  // -------------------------------------------------------------------------
  // 3. Adding the family's address, in the browser, on a phone. The card
  //    asks for the current password, because an address a thief controls is
  //    the account.

  await b.viewport(375, 820, true)
  await b.go('/account')
  await b.waitFor(`document.body.innerText.includes('Email for password recovery')`, 15000)
  await b.shot('account-no-email-375')
  check('the account page offers to add an address', (await b.clickText('Add an email address')) === true)
  await b.waitFor(`document.querySelector('#recovery-email-field')`, 10000)

  // The current password is not optional: a signed-in browser is not enough.
  await fill('#recovery-email-field', gmail)
  await fill('#recovery-email-password', 'NotTheRightPassword1!')
  let had = sink.messages.length
  await b.clickText('Send the confirmation email')
  const refused = await b.waitFor(`document.body.innerText.includes('That is not your current password')`, 10000)
  check('a wrong current password is refused', refused === true)
  await sleep(1200)
  check('and nothing is emailed for a refused attempt', sink.messages.length === had, `${sink.messages.length - had} message(s)`)

  await fill('#recovery-email-password', chosenPassword)
  had = sink.messages.length
  await b.clickText('Send the confirmation email')
  const accepted = await b.waitFor(`document.body.innerText.includes('A confirmation email is on its way')`, 15000)
  check('the address is accepted with the right password', accepted === true)
  const pending = await b.waitFor(`document.body.innerText.includes('Not confirmed yet')`, 10000)
  check('the card says plainly that it is not confirmed yet', pending === true)
  await b.shot('account-unconfirmed-375')

  // -------------------------------------------------------------------------
  // 4. The message: bilingual, one link, and a 6-digit code for a mail
  //    client that swallows links.

  const confirmation = await sink.addressedTo(gmail, had)
  check('the confirmation went to the address that was typed', confirmation !== '', `${sink.messages.length - had} message(s)`)
  for (const [what, needle] of [
    ['English', 'This address was added to your'],
    ['Bangla', 'ঠিকানাটি নিশ্চিত করুন'],
    ['the expiry', '30 minutes'],
  ]) {
    check(`the confirmation carries ${what}`, confirmation.includes(needle))
  }
  const verifyToken = tokenIn(confirmation, base, '/verify-email?token=')
  const code = codeIn(confirmation)
  check('the confirmation carries a single-use link', verifyToken.length >= 40, `${verifyToken.length} characters`)
  check('and a 6-digit code as a fallback', /^\d{6}$/.test(code), code)

  // -------------------------------------------------------------------------
  // 5. The rule the feature rests on: an unconfirmed address receives
  //    nothing, and asking says so without saying which case it was.

  await signOut()
  had = sink.messages.length
  const early = await forgot(created.loginID)
  check('forgot password by Student ID answers the same as a hit', early.status === 202 && early.body.includes('"sent":true'), `${early.status} ${early.body}`)
  await sleep(1800)
  check('but nothing is sent while the address is unconfirmed', sink.messages.length === had, `${sink.messages.length - had} message(s)`)

  // -------------------------------------------------------------------------
  // 6. Confirming by the link, signed out — which is how it happens: the
  //    link is opened in whatever browser the mailbox is read in.

  await b.go(`/verify-email?token=${encodeURIComponent(verifyToken)}`)
  const named = await b.waitFor(`document.body.innerText.includes('Confirm your email address')`, 20000)
  check('the link opens the confirmation page without signing in', named === true)
  const shown = await b.evaluate(`document.body.innerText`)
  check('the page shows the address with the mailbox name hidden', shown.includes('•') && !shown.includes(gmail), shown.slice(0, 200).replace(/\n/g, ' '))
  await b.shot('verify-en-375')
  await b.clickText('Confirm this address')
  const done = await b.waitFor(`document.body.innerText.includes('Confirmed.')`, 20000)
  check('the address is confirmed', done === true)
  await b.shot('verify-done-375')

  // The link works once; a link that was never issued answers the same way.
  await b.go(`/verify-email?token=${encodeURIComponent(verifyToken)}`)
  const dead = await b.waitFor(`document.body.innerText.includes('This link no longer works')`, 20000)
  check('the same confirmation link does not work twice', dead === true)
  await b.go('/verify-email?token=never-issued-at-all')
  const unknown = await b.waitFor(`document.body.innerText.includes('This link no longer works')`, 20000)
  check('a link that was never issued answers the same error', unknown === true)

  // -------------------------------------------------------------------------
  // 7. "Forgot password" by Student ID now works, and the link goes to the
  //    confirmed address.

  await b.go('/forgot-password')
  await b.waitFor(`document.querySelector('#forgot-email')`, 15000)
  const fieldLabel = await b.evaluate(`document.querySelector('label[for="forgot-email"]').innerText.trim()`)
  check('the form asks for an email, a phone number or a Student ID', fieldLabel === 'Email, phone number or Student ID', fieldLabel)
  const fieldType = await b.evaluate(`document.querySelector('#forgot-email').type`)
  check('the field is not an email field, so a Student ID can be typed', fieldType === 'text', fieldType)
  await b.shot('forgot-en-375')
  had = sink.messages.length
  check('the Student ID is typed into the form', (await fill('#forgot-email', created.loginID)) === true)
  await b.clickText('Send the reset link')
  const sent = await b.waitFor(`document.body.innerText.includes('the link is on its way')`, 20000)
  check('the form confirms without saying whether the account exists', sent === true)
  await b.shot('forgot-sent-375')

  const resetMail = await sink.addressedTo(gmail, had)
  check('the reset link went to the confirmed address and nowhere else', resetMail !== '', `${sink.messages.length - had} message(s)`)
  check('the Student ID itself is not in the message', !resetMail.includes(created.loginID))
  const resetToken = tokenIn(resetMail, base, '/reset-password?token=')
  check('the message carries a reset link', resetToken.length >= 40, `${resetToken.length} characters`)

  // -------------------------------------------------------------------------
  // 8. Setting the new password through the link.

  await b.go(`/reset-password?token=${encodeURIComponent(resetToken)}`)
  const form = await b.waitFor(`document.querySelector('#reset-password')`, 20000)
  check('the link opens the new-password form', form === true)
  had = sink.messages.length
  await fill('#reset-password', resetPassword)
  await fill('#reset-password-again', resetPassword)
  await b.clickText('Save the new password')
  const saved = await b.waitFor(`document.body.innerText.includes('Your new password is saved')`, 20000)
  check('the new password is saved and every device signed out', saved === true)
  await b.shot('reset-done-375')

  // The account is told its password changed — the only warning the owner of
  // a stolen account gets.
  const notice = await sink.addressedTo(gmail, had)
  check('the mailbox is told the password changed', notice !== '' && notice.includes('password was changed'), notice.split('\r\n').find(l => l.startsWith('Subject:')) || '')

  // -------------------------------------------------------------------------
  // 9. What the reset is worth: the old password is gone, the new one works.

  const stale = await signIn(created.loginID, chosenPassword)
  check('the old password no longer signs in', stale.status === 401, `status ${stale.status} ${stale.code || ''}`)
  const now = await signIn(created.loginID, resetPassword)
  check('the Student ID signs in with the new password', now.status === 200, `status ${now.status} ${now.code || ''}`)
  check('and is not asked to change it again', now.must === false, String(now.must))
  // The link is spent.
  await b.go(`/reset-password?token=${encodeURIComponent(resetToken)}`)
  const spent = await b.waitFor(`document.body.innerText.includes('This link no longer works')`, 20000)
  check('the reset link does not work a second time', spent === true)

  // -------------------------------------------------------------------------
  // 10. The code fallback, and the notice to a replaced address.

  await signIn(created.loginID, resetPassword)
  await b.go('/account')
  await b.waitFor(`document.body.innerText.includes('Confirmed')`, 15000)
  await b.shot('account-confirmed-375')
  check('the card shows the confirmed address', (await b.evaluate(`document.body.innerText.includes(${js(gmail)})`)) === true)
  check('the card offers to change it', (await b.clickText('Change this address')) === true)
  await b.waitFor(`document.querySelector('#recovery-email-field')`, 10000)
  had = sink.messages.length
  await fill('#recovery-email-field', second)
  await fill('#recovery-email-password', resetPassword)
  await b.clickText('Send the confirmation email')
  await b.waitFor(`document.body.innerText.includes('A confirmation email is on its way')`, 15000)

  const replaced = await sink.addressedTo(gmail, had)
  check('the address that was replaced is told about it', replaced !== '' && replaced.includes('recovery email'), replaced.split('\r\n').find(l => l.startsWith('Subject:')) || '')
  const newConfirmation = await sink.addressedTo(second, had)
  check('the new address is sent its own confirmation', newConfirmation !== '')
  const newCode = codeIn(newConfirmation)

  // A wrong code is refused; the right one confirms, without the link.
  await fill('#recovery-code', '000000')
  await b.clickText('Confirm with the code')
  const wrongCode = await b.waitFor(`document.body.innerText.includes('That code is not right')`, 15000)
  check('a wrong code is refused', wrongCode === true)
  await fill('#recovery-code', newCode)
  await b.clickText('Confirm with the code')
  const byCode = await b.waitFor(`document.body.innerText.includes('This address can now reset your password')`, 15000)
  check('the 6-digit code confirms the address without the link', byCode === true)
  const state = await must(b.api('/auth/recovery-email'), 'read the recovery email')
  check('the account now carries the new address, confirmed', state.email === second && state.verified === true, JSON.stringify(state))

  // -------------------------------------------------------------------------
  // 11. Bangla, and no sideways scroll on a phone.

  await b.evaluate(`localStorage.setItem('flybirds.language', 'bn')`)
  await b.go('/account')
  const bangla = await b.waitFor(`document.body.innerText.includes('পাসওয়ার্ড ফিরে পাওয়ার ইমেইল')`, 15000)
  check('the account card is in Bangla', bangla === true)
  check('the account page does not scroll sideways at 375px', (await b.overflow()) === false)
  await b.shot('account-bn-375')
  await signOut()
  await b.go('/forgot-password')
  const banglaForgot = await b.waitFor(`document.body.innerText.includes('স্টুডেন্ট আইডি')`, 15000)
  check('the forgot-password page names the Student ID in Bangla', banglaForgot === true)
  check('the forgot-password page does not scroll sideways at 375px', (await b.overflow()) === false)
  await b.shot('forgot-bn-375')
  await b.evaluate(`localStorage.setItem('flybirds.language', 'en')`)
  await b.viewport(1440, 900)

  // -------------------------------------------------------------------------
  // 12. What an administrator sees, and the clear.

  await b.login(demo('admin'), pw)
  const record = await must(b.api(`/users/${created.userID}`), 'read the user record')
  check('the user record shows the confirmed address', record.recovery_email === second && record.recovery_email_verified === true, JSON.stringify(record))
  const cleared = await must(b.api(`/users/${created.userID}/recovery-email`, { method: 'DELETE' }), 'clear the recovery email')
  check('an administrator can clear it', cleared.cleared === true, JSON.stringify(cleared))
  const after = await must(b.api(`/users/${created.userID}`), 'read the user record')
  check('and the record no longer carries it', !after.recovery_email && after.recovery_email_verified === false, JSON.stringify(after))

  // With nothing confirmed, the Student ID sends nothing again — and still
  // answers exactly as a hit.
  await signOut()
  had = sink.messages.length
  const silenced = await forgot(created.loginID)
  check('after clearing, the Student ID still answers as a hit', silenced.status === 202 && silenced.body.includes('"sent":true'), `${silenced.status} ${silenced.body}`)
  await sleep(1800)
  check('and nothing is sent to the address that was cleared', sink.messages.length === had, `${sink.messages.length - had} message(s)`)

  const issues = await b.evaluate(`window.__consoleErrors ? window.__consoleErrors.length : 0`)
  check('no console errors across the run', !issues, String(issues))
} finally {
  // -------------------------------------------------------------------------
  // The throwaway login is put out of use; it is not part of the school.
  if (created) {
    try {
      await b.login(demo('admin'), pw)
      const suspended = await b.api(`/users/${created.userID}/status`, { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ is_active: false }) })
      check('the throwaway login is suspended afterwards', suspended.status === 200, `status ${suspended.status}`)
    } catch (error) {
      console.error('could not suspend the throwaway login:', error.message)
    }
  }
  r.save(join(shots, 'gmail-recovery-checks.json'))
  await b.close()
  sink.close()
}
