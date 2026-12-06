// Run against a fresh demo school: see e2e/README.md.
// Staff photos (migration 1766): a teacher sets their own photo with the same
// crop step students use, the school setting decides whether it waits for
// approval, the head teacher approves or rejects with a reason, and the photo
// in use follows the person everywhere their avatar shows.
//
// It changes the disposable demo school: photos for demo.teacher and
// demo.teacher2, and the staff_photo_approval setting (restored at the end).
import { launch, reporter, sleep } from './cdp.mjs'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { deflateSync } from 'node:zlib'

const here = dirname(fileURLToPath(import.meta.url))
const base = process.env.E2E_BASE_URL || 'http://127.0.0.1:8092'
const pw = process.env.DEMO_PASSWORD
if (!pw) throw new Error('DEMO_PASSWORD is required')
const shots = process.env.E2E_SHOTS_DIR || join(here, 'shots', 'staff-photo')
mkdirSync(shots, { recursive: true })
const r = reporter(), check = r.check
const b = await launch({ base, shots })
const email = who => `demo.${who}@demo.flybirds.test`
const js = v => JSON.stringify(v)
const gallery = ['# Staff photo screenshots', '', 'Fresh fbqa-cp1b demo school.', '']

// API calls as a role, outside the browser.
async function api(role) {
  const res = await fetch(`${base}/api/auth/login`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: js({ email: email(role), password: pw }) })
  if (res.status !== 200) throw new Error(`sign-in ${role}: ${res.status}`)
  const token = (await res.json()).data.access_token
  const call = async (method, path, body, contentType = 'application/json') => {
    const x = await fetch(`${base}/api${path}`, {
      method,
      headers: { Authorization: `Bearer ${token}`, ...(body ? { 'Content-Type': contentType } : {}) },
      body: body ? (Buffer.isBuffer(body) ? body : js(body)) : undefined,
    })
    const j = await x.json().catch(() => ({}))
    return { status: x.status, data: j.data, code: j.error?.code }
  }
  // A file's status and a fingerprint of its bytes.
  call.raw = async path => {
    const x = await fetch(`${base}/api${path}`, { headers: { Authorization: `Bearer ${token}` } })
    const buf = Buffer.from(await x.arrayBuffer())
    return { status: x.status, print: `${buf.length}:${buf.subarray(0, 48).toString('hex')}` }
  }
  return call
}

// A test portrait: a face-like blob on a light background, so the crop step
// has something to frame.
function png(w, h, pixel) {
  const crc = buf => { let c, t = []; for (let n = 0; n < 256; n++) { c = n; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; t[n] = c >>> 0 } let x = 0xffffffff; for (const v of buf) x = t[(x ^ v) & 255] ^ (x >>> 8); return (x ^ 0xffffffff) >>> 0 }
  const chunk = (type, data) => { const len = Buffer.alloc(4); len.writeUInt32BE(data.length); const td = Buffer.concat([Buffer.from(type), data]); const c = Buffer.alloc(4); c.writeUInt32BE(crc(td)); return Buffer.concat([len, td, c]) }
  const ihdr = Buffer.alloc(13); ihdr.writeUInt32BE(w, 0); ihdr.writeUInt32BE(h, 4); ihdr[8] = 8; ihdr[9] = 6
  const rows = []
  for (let y = 0; y < h; y++) { const row = Buffer.alloc(1 + w * 4); for (let x = 0; x < w; x++) row.set(pixel(x, y), 1 + x * 4); rows.push(row) }
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', ihdr), chunk('IDAT', deflateSync(Buffer.concat(rows))), chunk('IEND', Buffer.alloc(0))])
}
const portrait = (skin, back) => png(800, 600, (x, y) => ((x - 400) ** 2 / 1.4 + (y - 280) ** 2 < 160 ** 2 ? skin : back))
const firstPath = join(shots, 'portrait-1.png'), secondPath = join(shots, 'portrait-2.png'), thirdPath = join(shots, 'portrait-3.png')
writeFileSync(firstPath, portrait([222, 184, 150, 255], [220, 232, 240, 255]))
writeFileSync(secondPath, portrait([205, 164, 128, 255], [232, 240, 220, 255]))
writeFileSync(thirdPath, portrait([190, 150, 118, 255], [240, 226, 232, 255]))

async function setFile(selector, path) {
  const { root } = await b.send('DOM.getDocument', { depth: -1 })
  const { nodeId } = await b.send('DOM.querySelector', { nodeId: root.nodeId, selector })
  if (!nodeId) throw new Error(`no ${selector}`)
  await b.send('DOM.setFileInputFiles', { nodeId, files: [path] })
}
const click = selector => b.evaluate(`(() => { const el = document.querySelector(${js(selector)}); if (!el || el.disabled) return false; el.click(); return true })()`)
const clickText = (label, scope = 'main') => b.evaluate(`(() => { const el = [...document.querySelectorAll(${js(scope)} + ' button')].find(e => e.offsetParent !== null && e.innerText.trim() === ${js(label)}); if (!el || el.disabled) return false; el.click(); return true })()`)
const setValue = (selector, value) => b.evaluate(`(() => { const el = document.querySelector(${js(selector)}); if (!el) return false; const proto = el.tagName === 'SELECT' ? HTMLSelectElement : el.type === 'checkbox' ? HTMLInputElement : HTMLInputElement; Object.getOwnPropertyDescriptor(proto.prototype, 'value').set.call(el, ${js(String(value))}); el.dispatchEvent(new Event('change', { bubbles: true })); el.dispatchEvent(new Event('input', { bubbles: true })); return true })()`)
async function language(lang) { await b.evaluate(`localStorage.setItem('flybirds.language', ${js(lang)})`) }
async function theme(mode) { await b.evaluate(`localStorage.setItem('flybirds.theme', ${js(mode)})`) }
// Set a photo through the profile's own crop step, the way a person does.
async function uploadThroughCropper(path) {
  await b.waitFor(`!!document.querySelector('[data-staff-photo-input]')`, 20000)
  await setFile('[data-staff-photo-input]', path)
  await b.waitFor(`!!document.querySelector('[data-photo-cropper] canvas') && !!document.querySelector('[data-photo-submit]')`, 20000)
  return true
}
// A capture only reloads the page when it has to: the language, the theme or
// the address changed. A screenshot of a step in progress (the crop frame)
// must not navigate, or the step is lost.
async function capture(name, { lang = null, dark = null, width = 1366, path = null } = {}) {
  await b.viewport(width, width <= 420 ? 800 : 900, width <= 420)
  if (lang !== null) await language(lang)
  if (dark !== null) await theme(dark ? 'dark' : 'light')
  if (path) await b.go(path)
  else if (lang !== null || dark !== null) await b.go(await b.evaluate('location.pathname'))
  await sleep(900)
  check(`${name}: no horizontal page scroll`, !(await b.overflow()))
  await b.shot(name, true)
  gallery.push(`- [${name}](${name}.png) — ${(lang || 'en').toUpperCase()}, ${dark ? 'dark' : 'light'}, ${width}px`)
}

const admin = await api('admin'), teacher = await api('teacher'), colleague = await api('teacher2'), head = await api('head')
// School settings are saved whole, the way the page saves them, so changing
// one switch is a round trip: read, change it, write it back.
async function setApproval(on) {
  const current = (await admin('GET', '/school/settings')).data
  return admin('PUT', '/school/settings', { ...current, staff_photo_approval: on })
}
const settingsBefore = (await admin('GET', '/school/settings')).data
const mine = (await teacher('GET', '/staff/me/profile')).data
const theirs = (await colleague('GET', '/staff/me/profile')).data
const headStaff = (await head('GET', '/staff/me/profile')).data
const live = who => who.raw(`/staff/profiles/${mine.id}/photo`)
// Own profile, with the banner and the photo buttons: /staff/me is the small
// self-service page that links to it.
const own = `/staff/profiles/${mine.id}`

try {
  check('the demo teacher has an employee record', !!mine?.id && !!theirs?.id && theirs.id !== mine.id)
  // A rerun starts from the default: approval off and neither teacher has a
  // photo, so the first steps see the initials a new school starts with.
  await setApproval(false)
  for (const id of [mine.id, theirs.id]) await admin('DELETE', `/staff/employees/${id}/photo`)
  check('the school starts with staff photo approval off', (await admin('GET', '/school/settings')).data.staff_photo_approval === false)

  // --- Approval off: the photo applies at once --------------------------
  await b.viewport(1366, 900)
  await b.login(email('admin'), pw)
  await b.go('/admin/school-settings')
  await b.waitFor(`!!document.querySelector('[data-staff-photo-setting]')`, 20000)
  check('settings: the staff approval setting is shown and off', await b.evaluate(`document.querySelector('[data-staff-photo-setting]')?.checked === false`))
  await capture('settings-en-1366', { lang: 'en', dark: false, path: '/admin/school-settings' })

  await b.login(email('teacher'), pw)
  await language('en'); await theme('light')
  await b.go(own)
  await b.waitFor(`!!document.querySelector('main .pr-hero h1')`, 20000)
  check('teacher: the profile banner starts with initials, not a photo', await b.evaluate(`!document.querySelector('main .pr-hero img')`))
  check('teacher: the header avatar starts with initials', await b.evaluate(`!document.querySelector('header .shell-avatar img')`))
  await uploadThroughCropper(firstPath)
  check('teacher: the crop step shows the photo guidance', await b.evaluate(`!!document.querySelector('[data-photo-cropper]') && (document.querySelector('main')?.innerText ?? '').includes('For a good photo')`))
  await capture('crop-en-1366')
  await b.waitFor(`!!document.querySelector('[data-photo-submit]')`, 20000)
  await click('[data-photo-submit]')
  check('teacher: the banner shows the new photo without a reload', await b.waitFor(`!!document.querySelector('main .pr-hero img')`, 25000))
  check('teacher: the header avatar shows it too, on the same page', await b.waitFor(`!!document.querySelector('header .shell-avatar img')`, 25000))
  const afterFirst = (await teacher('GET', '/staff/me/profile')).data
  check('approval off: the photo is in use at once, with a version', !!afterFirst.photo_version && !afterFirst.photo_status)
  const firstPrint = await live(teacher)
  check('approval off: the stored photo is served', firstPrint.status === 200)
  check('approval off: nothing waits for approval', (await head('GET', '/staff/photo-reviews')).data.total === 0)
  await capture('own-photo-en-360', { lang: 'en', dark: false, width: 360 })
  await capture('own-photo-bn-dark-360', { lang: 'bn', dark: true, width: 360 })

  // Remove it: back to initials, and the photo is gone from the server.
  await b.viewport(1366, 900)
  await language('en'); await theme('light')
  await b.go(own)
  await b.waitFor(`!!document.querySelector('main .pr-hero img')`, 20000)
  await clickText('Remove photo')
  check('teacher: removing the photo brings the initials back without a reload', await b.waitFor(`!document.querySelector('main .pr-hero img')`, 25000))
  check('removed: the profile has no photo version', !(await teacher('GET', '/staff/me/profile')).data.photo_version)
  check('removed: the photo is no longer served', (await live(teacher)).status === 404)

  // --- Permissions -------------------------------------------------------
  check('a colleague may not set this teacher\'s photo', (await colleague('PUT', `/staff/employees/${mine.id}/photo`, portrait([0, 0, 0, 255], [255, 255, 255, 255]), 'image/png')).status === 403)
  check('a colleague may not open the staff photo queue', (await colleague('GET', '/staff/photo-reviews')).status === 403)
  check('a colleague may not approve a staff photo', (await colleague('POST', `/staff/photo-reviews/${mine.id}/approve`)).status === 403)
  check('the head teacher may open the queue', (await head('GET', '/staff/photo-reviews')).status === 200)

  // --- Approval on: the photo waits --------------------------------------
  await b.login(email('admin'), pw)
  await b.go('/admin/school-settings')
  await b.waitFor(`!!document.querySelector('[data-staff-photo-setting]')`, 20000)
  await click('[data-staff-photo-setting]')
  await clickText('Save profile')
  await sleep(1200)
  check('settings: turning staff approval on is saved', (await admin('GET', '/school/settings')).data.staff_photo_approval === true)

  await b.login(email('teacher'), pw)
  await b.go(own)
  await b.waitFor(`!!document.querySelector('main .pr-hero h1')`, 20000)
  await uploadThroughCropper(secondPath)
  await click('[data-photo-submit]')
  check('approval on: the teacher is told the photo is waiting', await b.waitFor(`!!document.querySelector('[data-photo-pending]')`, 25000))
  check('approval on: the waiting photo is shown back to its owner', await b.waitFor(`!!document.querySelector('[data-staff-photo] figure img')`, 25000))
  const waiting = (await teacher('GET', '/staff/me/photo-state')).data
  check('approval on: the state is pending and needs approval', waiting.status === 'pending' && waiting.needs_approval === true)
  check('approval on: no photo is in use yet', (await live(teacher)).status === 404)
  await capture('pending-en-360', { lang: 'en', dark: false, width: 360 })

  // The head teacher rejects it with a reason, which the teacher sees.
  await b.login(email('head'), pw)
  await b.go('/photo-reviews')
  await b.waitFor(`!!document.querySelector('[data-staff-photo-reviews]')`, 20000)
  check('head: the staff queue shows the waiting photo', await b.waitFor(`!!document.querySelector('[data-staff-photo-review="${mine.id}"] img')`, 25000))
  check('head: the queue names the member of staff', await b.evaluate(`(document.querySelector('[data-staff-photo-review="${mine.id}"]')?.innerText ?? '').includes(${js(mine.name_en)})`))
  await capture('reviews-en-1366', { path: '/photo-reviews' })
  await b.waitFor(`!!document.querySelector('[data-staff-photo-review="${mine.id}"] img')`, 25000)
  await capture('reviews-bn-dark-360', { lang: 'bn', dark: true, width: 360, path: '/photo-reviews' })
  await language('en')
  await theme('light')
  await b.go('/photo-reviews')
  await b.waitFor(`!!document.querySelector('[data-staff-photo-review="${mine.id}"] img')`, 25000)
  await clickText('Reject', `[data-staff-photo-review="${mine.id}"]`)
  await b.waitFor(`!!document.querySelector('[data-reject-staff-reason]')`, 15000)
  await clickText('Please use a plain, light background.', `[data-staff-photo-review="${mine.id}"]`)
  await clickText('Reject photo', `[data-staff-photo-review="${mine.id}"]`)
  check('head: the rejected photo leaves the queue', await b.waitFor(`!document.querySelector('[data-staff-photo-review="${mine.id}"]')`, 25000))

  await b.login(email('teacher'), pw)
  await b.go(own)
  check('teacher: sees the rejection and its reason', await b.waitFor(`(document.querySelector('[data-photo-rejected]')?.innerText ?? '').includes('plain, light background')`, 25000))
  check('rejected: still no photo in use', (await live(teacher)).status === 404)

  // A second try, approved this time.
  await uploadThroughCropper(thirdPath)
  await click('[data-photo-submit]')
  check('teacher: the second photo waits in turn', await b.waitFor(`!!document.querySelector('[data-photo-pending]')`, 25000))
  const approved = await head('POST', `/staff/photo-reviews/${mine.id}/approve`)
  check('head: approving the photo succeeds', approved.status === 200)
  check('approving twice is refused as not_pending', (await head('POST', `/staff/photo-reviews/${mine.id}/approve`)).code === 'not_pending')
  const afterApproval = (await teacher('GET', '/staff/me/profile')).data
  check('approved: the photo is in use with a new version', !!afterApproval.photo_version && afterApproval.photo_version !== afterFirst.photo_version)
  check('approved: the stored photo differs from the first one', (await live(teacher)).print !== firstPrint.print)
  check('approved: the waiting copy is not kept', (await teacher.raw('/staff/me/photo-submission/image')).status === 404)
  check('teacher: the open profile picks the approved photo up without a reload', await b.waitFor(`!!document.querySelector('main .pr-hero img')`, 40000))

  // --- The administrator sets and removes any staff photo ----------------
  const adminSet = await admin('PUT', `/staff/employees/${theirs.id}/photo`, portrait([200, 160, 124, 255], [226, 226, 240, 255]), 'image/png')
  check('admin: may set another employee\'s photo', adminSet.status === 200 && !!adminSet.data?.photo_version)
  check('admin: an office change never waits for approval', (await admin('GET', '/staff/photo-reviews')).data.total === 0)
  check('admin: the head teacher\'s own photo would not wait either', (await head('GET', '/staff/me/photo-state')).data.needs_approval === false && !!headStaff.id)

  // --- Everywhere the avatar shows --------------------------------------
  await b.login(email('admin'), pw)
  await b.go('/admin/staff')
  check('staff list: the photo is used in the list', await b.waitFor(`!![...document.querySelectorAll('main button')].find(e => e.innerText.includes(${js(mine.name_en)}))?.querySelector('img')`, 25000))
  await b.go(`/staff/profiles/${mine.id}`)
  check('profile banner: the office sees the photo too', await b.waitFor(`!!document.querySelector('main .pr-hero img')`, 25000))

  // Routine cards name the teacher of each period with their avatar.
  const sessions = (await admin('GET', '/academic/sessions?page=1&page_size=50')).data.items
  const current = sessions.find(s => s.is_current) || sessions[0]
  const slots = (await admin('GET', `/routines/classes?session_id=${current.id}&page=1&page_size=100`)).data.items
  const slot = slots.find(s => s.teacher_id === mine.id) || slots[0]
  check('the demo routine has a period for this teacher', !!slot && slot.teacher_id === mine.id)
  if (slot) {
    await b.go('/admin/routines')
    await b.waitFor(`!!document.querySelector('main select')`, 20000)
    const selects = `[...document.querySelectorAll('main select')]`
    await b.evaluate(`(() => { const set = (el, v) => { Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(el, v); el.dispatchEvent(new Event('change', { bubbles: true })) }; const s = ${selects}; set(s[0], ${js(current.id)}); return true })()`)
    await sleep(500)
    await b.evaluate(`(() => { const set = (el, v) => { Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(el, v); el.dispatchEvent(new Event('change', { bubbles: true })) }; const s = ${selects}; set(s[1], ${js(slot.class_id)}); return true })()`)
    await sleep(500)
    await b.evaluate(`(() => { const set = (el, v) => { Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(el, v); el.dispatchEvent(new Event('change', { bubbles: true })) }; const s = ${selects}; set(s[2], ${js(slot.section_id)}); return true })()`)
    check('routine cards: the teacher card carries the photo', await b.waitFor(`!!document.querySelector('main article img')`, 25000))
    await capture('routine-en-1366', { width: 1366 })
  }

  // The class teacher card on the sections page.
  const teachers = (await admin('GET', `/academic/class-teachers?session_id=${current.id}`)).data ?? []
  let assigned = teachers.find(s => s.employee_id === mine.id) || teachers.find(s => s.employee_id)
  // A fresh school may have no class teacher yet; make this teacher one. The
  // assignment stays: it is ordinary school data, and this is a demo school.
  const emptySection = teachers.find(s => !s.employee_id)
  if (!assigned && emptySection) {
    const put = await admin('PUT', `/academic/sections/${emptySection.section_id}/class-teacher`, { employee_id: mine.id })
    if (put.status === 200) assigned = { ...emptySection, employee_id: mine.id }
  }
  check('a class teacher is assigned to show beside the section', !!assigned?.employee_id)
  if (assigned?.employee_id) {
    if (assigned.employee_id !== mine.id && assigned.employee_id !== theirs.id) await admin('PUT', `/staff/employees/${assigned.employee_id}/photo`, portrait([210, 170, 132, 255], [232, 226, 240, 255]), 'image/png')
    await b.go('/admin/academic/sections')
    check('class teacher card: the photo is used beside the section', await b.waitFor(`!!document.querySelector('main li img')`, 25000))
  }

  // Removing a photo as the office brings the initials back.
  check('admin: may remove another employee\'s photo', (await admin('DELETE', `/staff/employees/${theirs.id}/photo`)).status === 200)
  check('removed: that employee has no photo version', !(await admin('GET', `/staff/profiles/${theirs.id}`)).data.photo_version)
  check('removed: their photo is no longer served', (await admin.raw(`/staff/profiles/${theirs.id}/photo`)).status === 404)
} catch (error) { check('script error', false, error.stack) } finally {
  // Put the setting back the way the school had it.
  await setApproval(settingsBefore.staff_photo_approval).catch(() => null)
  check('no browser JavaScript errors', b.errors.length === 0, b.errors.slice(0, 3).join(' | '))
  writeFileSync(join(shots, 'index.md'), gallery.join('\n') + '\n')
  r.save(join(shots, 'results.json'))
  await b.close()
}
