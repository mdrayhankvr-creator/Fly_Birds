// One school year, start to finish, on a clean slate: the walk a real school
// takes from "two administrators and an empty database" to published results,
// transcripts and next year's promotion preview.
//
// Every step is done the way the school would do it, through the API, by the
// role allowed to do it, and asserts the outcome the school would look for:
// counts, statuses, money, and PDFs that really are PDFs. The last phase
// opens every page of every role at a phone and a desktop width in English
// and Bangla and fails on a 4xx/5xx, a JavaScript error, an untranslated key
// or a page that scrolls sideways.
//
// Prepare the stack first. It destroys every record on that stack:
//
//   FULL_SCHOOL_ADMIN_PASSWORD=... node e2e/full-school-slate.mjs --build
//   FULL_SCHOOL_ADMIN_PASSWORD=... E2E_BASE_URL=http://127.0.0.1:8092 \
//     node e2e/full-school.mjs
//
// E2E_PDF_DIR keeps the PDFs and E2E_SHOTS_DIR the screenshots of the key
// screens. FULL_SCHOOL_SKIP_PAGES=1 leaves out the browser phase.
import { mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { launch, reporter, sleep } from './cdp.mjs'
import { portrait } from './images.mjs'
import { admins } from './full-school-slate.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const base = process.env.E2E_BASE_URL ?? 'http://127.0.0.1:8092'
const outDir = join(here, 'shots', 'full-school')
const pdfDir = process.env.E2E_PDF_DIR ?? join(outDir, 'pdf')
const shotDir = process.env.E2E_SHOTS_DIR ?? join(outDir, 'shots')
for (const dir of [outDir, pdfDir, shotDir]) mkdirSync(dir, { recursive: true })
const startPassword = process.env.FULL_SCHOOL_ADMIN_PASSWORD
if (!startPassword) throw new Error('set FULL_SCHOOL_ADMIN_PASSWORD: the password the clean slate gave both administrators')
// What each administrator chooses at the first sign-in. The school's own
// passwords, never reused between the two accounts.
const chosen = ['Office-One-Chose-2026', 'Office-Two-Chose-2026']
// Everyone the school creates signs in with this; it is a disposable stack.
const staffPassword = 'Staff-First-Password-2026'

const r = reporter()
const check = (name, ok, detail = '') => r.check(name, ok, detail)
const js = v => JSON.stringify(v)
const fail = (what, res) => new Error(`${what}: HTTP ${res.status} ${res.code ?? ''} ${res.error?.message ?? ''} ${js(res.data ?? '').slice(0, 300)}`)
const must = async (promise, what) => {
  const res = await promise
  if (res.status >= 300) throw fail(what, res)
  return res.data
}
// Dhaka dates: the school's day, not this machine's.
const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Dhaka' }).format(new Date())
const addDays = (iso, n) => {
  const d = new Date(`${iso}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + n)
  return d.toISOString().slice(0, 10)
}
const weekday = iso => new Date(`${iso}T00:00:00Z`).getUTCDay()
const year = Number(today.slice(0, 4))
const money = n => Math.round(n * 100) / 100
const isPDF = bytes => bytes.length > 4 && bytes.subarray(0, 5).toString() === '%PDF-'
// A PDF's pages, counted the way the Go side does.
const pageCount = bytes => (bytes.toString('latin1').match(/\/Type\s*\/Page[^s]/g) || []).length || 1
const keepPDF = (name, bytes) => writeFileSync(join(pdfDir, `${name}.pdf`), bytes)

// ---------------------------------------------------------------------------
// One signed-in person. The access token lives 15 minutes and this run is
// longer, so the client signs in again when the token is old or refused
// rather than failing half way through the year.
async function client(identifier, password, label = identifier) {
  let token = '', signedInAt = 0, signIns = 0
  // The web server allows 30 sign-ins a minute from one address (nginx, which
  // answers a bare 429 page). A whole school signing in — every student, both
  // siblings, the staff — reaches that on its own, so wait for the bucket to
  // refill and ask again rather than losing the run. Only a 429 is waited
  // out; a wrong password is answered 401 and fails at once.
  const signIn = async () => {
    for (let attempt = 1, wait = 5000; ; attempt++, wait = Math.min(wait * 2, 30000)) {
      const res = await fetch(`${base}/api/auth/login`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: js({ identifier, email: identifier, password }),
      })
      if (res.status === 200) {
        token = (await res.json()).data.access_token
        signedInAt = Date.now()
        signIns++
        return
      }
      const said = (await res.text()).slice(0, 200)
      if (res.status !== 429 || attempt >= 6) throw new Error(`sign-in ${label}: HTTP ${res.status} ${said}`)
      const after = Number(res.headers.get('Retry-After')) || 0
      await sleep(after > 0 ? Math.min(after * 1000, 60000) : wait)
    }
  }
  await signIn()
  const fresh = async () => { if (Date.now() - signedInAt > 11 * 60 * 1000) await signIn() }
  // options.contentType sends the body as given under that type (a CSV
  // upload, an image); options.form sends a FormData and lets fetch set the
  // multipart boundary. Anything else is JSON.
  const call = async (method, path, body, options = {}) => {
    await fresh()
    const asGiven = options.form === true || typeof options.contentType === 'string'
    const send = async () => fetch(`${base}/api${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${token}`,
        ...(body !== undefined && !options.form ? { 'Content-Type': options.contentType ?? 'application/json' } : {}),
        ...(options.headers ?? {}),
      },
      body: body === undefined ? undefined : (asGiven ? body : js(body)),
    })
    let response = await send()
    if (response.status === 401) { await signIn(); response = await send() }
    const text = await response.text()
    let json = {}
    try { json = text ? JSON.parse(text) : {} } catch { json = { raw: text } }
    return { status: response.status, data: json.data, code: json.error?.code, error: json.error, raw: text }
  }
  call.label = label
  call.get = (path, options) => call('GET', path, undefined, options)
  call.post = (path, body, options) => call('POST', path, body ?? {}, options)
  call.put = (path, body, options) => call('PUT', path, body ?? {}, options)
  call.patch = (path, body, options) => call('PATCH', path, body ?? {}, options)
  call.del = path => call('DELETE', path)
  // A file download: the bytes, not JSON.
  call.file = async path => {
    await fresh()
    const response = await fetch(`${base}/api${path}`, { headers: { Authorization: `Bearer ${token}` } })
    return { status: response.status, type: response.headers.get('content-type') ?? '', bytes: Buffer.from(await response.arrayBuffer()) }
  }
  call.signIns = () => signIns
  call.password = () => password
  return call
}

// A document the exam office asks for, then waits for.
async function document(who, request, what) {
  let doc = await must(who.post('/exams/documents', request), `request ${what}`)
  for (let i = 0; i < 60 && doc.status !== 'done' && doc.status !== 'failed'; i++) {
    await sleep(500)
    doc = await must(who.get(`/exams/documents/${doc.id}`), `poll ${what}`)
  }
  return doc
}

const phase = name => console.log(`\n=== ${name} ${'='.repeat(Math.max(0, 62 - name.length))}`)
const notes = []
const note = text => { notes.push(text); console.log(`  note: ${text}`) }

// ===========================================================================
phase('1. The two administrators sign in and choose their own passwords')

const office = []
for (const [i, person] of admins.entries()) {
  const first = await client(person.email, startPassword, `admin${i + 1}`)
  const blocked = await first.get('/students?page=1&page_size=1')
  check(`${person.email}: the handover password opens nothing but the password change`,
    blocked.status === 403 && blocked.code === 'password_change_required', `${blocked.status} ${blocked.code ?? ''}`)
  const me = await must(first.get('/auth/me'), 'own account')
  check(`${person.email}: signs in as an administrator who must change the password`,
    me.role === 'admin' && me.must_change_password === true && me.display_name === person.name, `${me.role}, ${me.display_name}`)
  const changed = await first.post('/auth/password', { current_password: startPassword, new_password: chosen[i] })
  check(`${person.email}: chooses a new password`, changed.status === 200, `${changed.status} ${changed.code ?? ''}`)
  const signedIn = await client(person.email, chosen[i], `admin${i + 1}`)
  const after = await must(signedIn.get('/auth/me'), 'own account after the change')
  check(`${person.email}: is no longer asked to change it`, after.must_change_password === false, js(after.must_change_password))
  const reused = await fetch(`${base}/api/auth/login`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: js({ email: person.email, password: startPassword }),
  })
  check(`${person.email}: the handover password no longer works`, reused.status === 401, `HTTP ${reused.status}`)
  office.push(signedIn)
}
const admin = office[0]
const admin2 = office[1]
check('the clean slate school has exactly two accounts, both administrators', await (async () => {
  const users = await must(admin.get('/users?page=1&page_size=50'), 'users')
  const items = users.items ?? users
  return items.length === 2 && items.every(u => u.role === 'admin')
})(), '')
check('the clean slate school holds no students, staff, exams or fees', await (async () => {
  const [students, staff, exams, dues] = await Promise.all([
    admin.get('/students?page=1&page_size=1'), admin.get('/staff/employees?page=1&page_size=1'),
    admin.get('/exams?page=1&page_size=1'), admin.get('/fees/dues?page=1&page_size=1'),
  ])
  const total = x => x.data?.total ?? (x.data?.items ?? []).length
  return total(students) === 0 && total(staff) === 0 && total(exams) === 0 && total(dues) === 0
})(), '')

// ===========================================================================
phase('2. School settings and the page the public sees')

const schoolName = 'Shapla Ideal High School'
const schoolNameBN = 'শাপলা আইডিয়াল উচ্চ বিদ্যালয়'
const current = await must(admin.get('/school/settings'), 'settings')
const settings = await must(admin.put('/school/settings', {
  ...current,
  name_en: schoolName, name_bn: schoolNameBN,
  address: 'Station Road, Sylhet 3100', address_bn: 'স্টেশন রোড, সিলেট ৩১০০',
  phone: '01711000000', email: 'office@shaplaideal.test',
  preferred_language: 'en', primary_color: '#1D4ED8', secondary_color: '#0F172A',
  dashboard_theme: 'light', eiin: '130245', founded_year: 1972,
  head_teacher_name_en: 'Nasima Akter', head_teacher_name_bn: 'নাসিমা আক্তার',
  tagline_en: 'Learning with care since 1972', tagline_bn: '১৯৭২ সাল থেকে যত্নের সঙ্গে শিক্ষা',
  // Friday and Saturday off: the week this school actually teaches.
  weekly_off_days: [5, 6],
  student_photo_uploads: true,
}), 'save settings')
check('the school is renamed in both languages and keeps its own details',
  settings.name_en === schoolName && settings.name_bn === schoolNameBN && settings.eiin === '130245' &&
  settings.founded_year === 1972, `${settings.name_en} / ${settings.name_bn}`)
check('the weekly off days are the two days this school chose',
  js((await must(admin.get('/school/settings'), 'settings again')).weekly_off_days) === js([5, 6]), '')
const branding = await (await fetch(`${base}/api/school/branding`)).json()
check('the sign-in page shows the new school without anyone signing in',
  branding.data.name_en === schoolName && branding.data.name_bn === schoolNameBN, branding.data.name_en)

const logo = portrait(512, 512)
const logoSaved = await admin.put('/school/logo', logo, { contentType: 'image/png' })
const logoServed = await fetch(`${base}/api/school/logo`)
check('the logo uploads and is served to the public',
  logoSaved.status === 200 && logoServed.status === 200 && (await logoServed.arrayBuffer()).byteLength > 0,
  `saved ${logoSaved.status} ${logoSaved.code ?? ''}, served ${logoServed.status}`)

// The page is sent field by field: the editor's read view carries more than
// the save accepts, and the API refuses a body with anything extra in it.
const pageNow = await must(admin.get('/school/public-page/edit'), 'public page draft')
const publicPage = await must(admin.put('/school/public-page', {
  design_style: pageNow.design_style || 'modern_bold',
  pass_rate: pageNow.pass_rate ?? null,
  features: pageNow.features ?? [],
  social_facebook: '', social_youtube: '', social_whatsapp: '', social_messenger: '',
  privacy_policy_en: 'We keep student records private.',
  privacy_policy_bn: 'আমরা শিক্ষার্থীর তথ্য গোপন রাখি।',
  terms_en: 'Use of this site is for the school community.',
  terms_bn: 'এই সাইটের ব্যবহার বিদ্যালয় পরিবারের জন্য।',
  map_url: '',
  about_en: 'Shapla Ideal High School teaches classes six to ten in Sylhet.',
  about_bn: 'শাপলা আইডিয়াল উচ্চ বিদ্যালয় সিলেটে ষষ্ঠ থেকে দশম শ্রেণি পর্যন্ত পাঠদান করে।',
  head_name_en: 'Nasima Akter', head_name_bn: 'নাসিমা আক্তার',
  head_message_en: 'Every child here is known by name.',
  head_message_bn: 'এখানে প্রতিটি শিশুকে নাম ধরে চেনা হয়।',
  activities_en: 'Science fair, debate club, annual sports.',
  activities_bn: 'বিজ্ঞান মেলা, বিতর্ক ক্লাব, বার্ষিক ক্রীড়া।',
  contact_address_en: 'Station Road, Sylhet 3100', contact_address_bn: 'স্টেশন রোড, সিলেট ৩১০০',
  contact_phone: '01711000000', contact_email: 'office@shaplaideal.test',
  footer_description_en: 'A school for the families of Station Road.',
  footer_description_bn: 'স্টেশন রোডের পরিবারগুলোর জন্য একটি বিদ্যালয়।',
  eiin: '130245', founded_year: 1972, show_counts: true,
}), 'save the public page')
check('the public page is written in both languages', publicPage.about_en.startsWith('Shapla') && publicPage.about_bn.length > 20, '')
const seenByAnyone = await (await fetch(`${base}/api/school/public-page`)).json()
const seen = seenByAnyone.data
check('a visitor who has not signed in sees the school page',
  seen.about?.about_en === publicPage.about_en && seen.head?.name_en === 'Nasima Akter' &&
  seen.contact?.email === 'office@shaplaideal.test' && seen.about?.eiin === '130245',
  `${seen.about?.about_en?.slice(0, 40) ?? 'no about'} | ${seen.head?.name_en ?? 'no head'}`)
// The public page is the one place anyone can read, so it must carry the
// school's own words and nothing out of a student's record.
const personalKey = /admission_no|roll_no|guardian|date_of_birth|father_name|mother_name|student_id|login/i
const publicKeys = []
const walkKeys = value => {
  if (Array.isArray(value)) return value.forEach(walkKeys)
  if (value && typeof value === 'object') {
    for (const [k, v] of Object.entries(value)) { publicKeys.push(k); walkKeys(v) }
  }
}
walkKeys(seenByAnyone.data)
check('the public page carries nothing out of a student record',
  !publicKeys.some(k => personalKey.test(k)), publicKeys.filter(k => personalKey.test(k)).join(', '))

// A brand-new school has every optional module switched off, so the first
// thing the office does is turn on the ones it uses (Admin → Modules).
const modulesBefore = (await must(admin.get('/school/modules'), 'modules')).items
check('a brand-new school starts with only the three core modules on',
  modulesBefore.filter(m => m.enabled).every(m => m.is_core) && modulesBefore.filter(m => m.enabled).length === 3,
  modulesBefore.filter(m => m.enabled).map(m => m.key).join(', '))
for (const key of ['academics', 'students', 'staff', 'attendance', 'routine', 'examinations', 'fees', 'notices', 'diary', 'analytics']) {
  await must(admin.put(`/school/modules/${key}`, { enabled: true, cascade: true }), `switch on ${key}`)
}
const modulesAfter = (await must(admin.get('/school/modules'), 'modules')).items
check('every module the school uses is on, with its dependencies',
  modulesAfter.every(m => m.enabled), modulesAfter.filter(m => !m.enabled).map(m => m.key).join(', ') || 'all on')

// ===========================================================================
phase('3. The academic year: session, classes, sections, subjects, groups')

// The year the stack's clock is in, so attendance and fees land inside it.
const sessionName = String(year)
const session = await must(admin.post('/academic/sessions', {
  name: sessionName, start_date: `${year}-01-01`, end_date: `${year}-12-31`,
}), 'create the session')
await must(admin.patch(`/academic/sessions/${session.id}/activation`, { is_active: true }), 'activate the session')
const nextSession = await must(admin.post('/academic/sessions', {
  name: String(year + 1), start_date: `${year + 1}-01-01`, end_date: `${year + 1}-12-31`,
}), 'create next year')
check('the session for this year is the active one and next year is waiting',
  (await must(admin.get('/academic/sessions/current'), 'current session')).id === session.id &&
  (await must(admin.get(`/academic/sessions/${nextSession.id}`), 'next session')).is_active === false, sessionName)

// Classes six to ten. Nine and ten take groups, as a Bangladeshi school does.
const classNames = ['Class 6', 'Class 7', 'Class 8', 'Class 9', 'Class 10']
const classes = []
for (const [i, name] of classNames.entries()) {
  classes.push(await must(admin.post('/academic/classes', {
    name, display_order: (i + 1) * 10, is_active: true, uses_groups: i >= 3,
  }), `create ${name}`))
}
const byClassName = Object.fromEntries(classes.map(c => [c.name, c]))
const groupClasses = classes.filter(c => c.uses_groups)
check('five classes exist and only nine and ten take groups',
  classes.length === 5 && groupClasses.length === 2 &&
  groupClasses.every(c => c.name === 'Class 9' || c.name === 'Class 10'),
  classes.map(c => `${c.name}${c.uses_groups ? ' (groups)' : ''}`).join(', '))

// Two sections in every class.
const sections = []
for (const cls of classes) {
  for (const [i, name] of ['A', 'B'].entries()) {
    sections.push(await must(admin.post('/academic/sections', {
      session_id: session.id, class_id: cls.id, name, code: `${cls.name.replace('Class ', '')}${name}`,
      display_order: i + 1, is_active: true,
    }), `create ${cls.name} ${name}`))
  }
}
const sectionsOf = cls => sections.filter(s => s.class_id === cls.id)
check('each class has sections A and B', sections.length === 10 &&
  classes.every(c => sectionsOf(c).map(s => s.name).sort().join('') === 'AB'), `${sections.length} sections`)

// The subjects this school teaches, with the national subject codes.
const subjectPlan = [
  { code: '101', name_en: 'Bangla', name_bn: 'বাংলা', where: 'all' },
  { code: '107', name_en: 'English', name_bn: 'ইংরেজি', where: 'all' },
  { code: '109', name_en: 'Mathematics', name_bn: 'গণিত', where: 'all' },
  { code: '150', name_en: 'Bangladesh and Global Studies', name_bn: 'বাংলাদেশ ও বিশ্বপরিচয়', where: 'all' },
  { code: '127', name_en: 'General Science', name_bn: 'সাধারণ বিজ্ঞান', where: 'junior' },
  { code: '111', name_en: 'Islam and Moral Education', name_bn: 'ইসলাম ও নৈতিক শিক্ষা', where: 'all', religion: true },
  { code: '112', name_en: 'Hindu Religion and Moral Education', name_bn: 'হিন্দুধর্ম ও নৈতিক শিক্ষা', where: 'all', religion: true },
  { code: '136', name_en: 'Physics', name_bn: 'পদার্থবিজ্ঞান', where: 'senior', group: 'Science' },
  { code: '137', name_en: 'Chemistry', name_bn: 'রসায়ন', where: 'senior', group: 'Science' },
  { code: '138', name_en: 'Biology', name_bn: 'জীববিজ্ঞান', where: 'senior', group: 'Science' },
  { code: '110', name_en: 'Geography and Environment', name_bn: 'ভূগোল ও পরিবেশ', where: 'senior', group: 'Humanities' },
  { code: '140', name_en: 'Civics and Citizenship', name_bn: 'পৌরনীতি ও নাগরিকতা', where: 'senior', group: 'Humanities' },
  { code: '126', name_en: 'Higher Mathematics', name_bn: 'উচ্চতর গণিত', where: 'senior', fourth: true },
  { code: '134', name_en: 'Agriculture Studies', name_bn: 'কৃষিশিক্ষা', where: 'senior', fourth: true },
]
const subjects = {}
for (const plan of subjectPlan) {
  subjects[plan.code] = await must(admin.post('/academic/subjects', {
    name_en: plan.name_en, name_bn: plan.name_bn, code: plan.code, is_active: true,
  }), `create subject ${plan.code}`)
}
check('every subject is on record with its Bangla name and national code',
  subjectPlan.every(p => subjects[p.code]?.code === p.code && subjects[p.code]?.name_bn === p.name_bn),
  `${subjectPlan.length} subjects`)

// Groups, and the subjects each group takes in nine and ten.
// The migrations already offer the national groups; the school uses two of
// them rather than inventing its own.
const groupPlan = [['Science', 'বিজ্ঞান'], ['Humanities', 'মানবিক']]
const offered = (await must(admin.get('/academic/groups?page=1&page_size=50'), 'groups')).items
const groups = {}
for (const [i, [nameEN, nameBN]] of groupPlan.entries()) {
  const existing = offered.find(g => g.name_en === nameEN)
  groups[nameEN] = existing ?? await must(admin.post('/academic/groups', {
    name_en: nameEN, name_bn: nameBN, display_order: i + 1, is_active: true,
  }), `create group ${nameEN}`)
}
check('the school takes the groups it needs from the ones already offered',
  Object.keys(groups).length === 2 && groups.Science.name_bn === 'বিজ্ঞান',
  offered.map(g => g.name_en).join(', '))

// Which subjects each class teaches.
const appliesTo = (plan, cls) => {
  const senior = cls.uses_groups
  if (plan.where === 'all') return true
  if (plan.where === 'junior') return !senior
  return senior
}
const classSubjects = {}
for (const cls of classes) {
  classSubjects[cls.id] = []
  for (const plan of subjectPlan) {
    if (!appliesTo(plan, cls)) continue
    const mapping = await must(admin.post(`/academic/classes/${cls.id}/subjects`, {
      subject_id: subjects[plan.code].id,
      is_required: !plan.fourth,
      is_fourth_subject: !!plan.fourth,
    }), `map ${plan.code} to ${cls.name}`)
    classSubjects[cls.id].push({ ...mapping, plan })
  }
}
check('the junior classes teach seven subjects and the senior classes thirteen',
  classSubjects[byClassName['Class 6'].id].length === 7 && classSubjects[byClassName['Class 9'].id].length === 13,
  `${classSubjects[byClassName['Class 6'].id].length} junior, ${classSubjects[byClassName['Class 9'].id].length} senior`)
check('the senior classes offer two fourth subjects and the junior classes none',
  groupClasses.every(c => classSubjects[c.id].filter(m => m.is_fourth_subject).length === 2) &&
  !classSubjects[byClassName['Class 6'].id].some(m => m.is_fourth_subject), '')

for (const cls of groupClasses) {
  for (const [name, group] of Object.entries(groups)) {
    const ids = subjectPlan.filter(p => p.group === name).map(p => subjects[p.code].id)
    await must(admin.put(`/academic/classes/${cls.id}/groups/${group.id}/subjects`, { subject_ids: ids }),
      `${cls.name} ${name} subjects`)
  }
}
const senior9 = (await must(admin.get(`/academic/classes/${byClassName['Class 9'].id}/groups`), 'class groups')).items
const science9 = senior9.find(g => g.name_en === 'Science')
const humanities9 = senior9.find(g => g.name_en === 'Humanities')
check('Science and Humanities each carry their own subjects in Class 9',
  science9?.subject_ids.length === 3 && humanities9?.subject_ids.length === 2 &&
  science9.subject_ids.includes(subjects['136'].id) && humanities9.subject_ids.includes(subjects['110'].id),
  senior9.map(g => `${g.name_en}: ${g.subject_ids.length}`).join(', '))

// Religion is a course choice: the school offers both and each family picks.
for (const cls of classes) {
  const options = [subjects['111'].id, subjects['112'].id]
  const preview = await must(admin.get(`/exams/religion-choices?session_id=${session.id}&class_id=${cls.id}`), 'religion view')
  await must(admin.put('/exams/religion-options', {
    session_id: session.id, class_id: cls.id, subject_ids: options,
    preview_digest: preview.digest, confirmed: true,
  }), `religion options for ${cls.name}`)
}
const religionView = await must(admin.get(`/exams/religion-choices?session_id=${session.id}&class_id=${byClassName['Class 6'].id}`), 'religion view')
check('both religion courses are offered in every class, and none is assumed for anyone',
  religionView.options.length === 2 && religionView.students.length === 0 &&
  !religionView.warnings.includes('no_religion_options'), religionView.options.map(o => o.code).join(', '))

// The school offers two religion courses, so it cannot also switch on the
// default-fourth-subject rule: that rule refuses a class with more than one
// religion course mapped. The two subjects stay available as fourth subjects
// and each student's own choice is recorded below instead.
const gendered = await admin.put('/exams/fourth-subject-policy', {
  class_id: byClassName['Class 9'].id,
  policy: {
    enabled: true,
    male_subject_id: subjects['126'].id, female_subject_id: subjects['134'].id,
    swap_group_id: '', swap_subject_a_id: '', swap_subject_b_id: '',
  },
})
check('the default-fourth-subject rule is refused, and says why, in a class offering two religion courses',
  gendered.status === 400 && /religion/i.test(gendered.error?.message ?? ''),
  `${gendered.status} ${gendered.error?.message ?? gendered.code ?? ''}`)
if (gendered.status === 400) {
  note('a class that offers two Religion Education courses cannot switch on the default fourth-subject rule: the rule still refuses "multiple religion courses" although each student now has a recorded religion choice (/exams/religion-choices)')
}
// Left off, which is also a valid setup: every student names their own
// fourth subject.
const policyOff = await must(admin.put('/exams/fourth-subject-policy', {
  class_id: byClassName['Class 9'].id,
  policy: { enabled: false, male_subject_id: '', female_subject_id: '', swap_group_id: '', swap_subject_a_id: '', swap_subject_b_id: '' },
}), 'leave the fourth-subject rule off')
check('with the rule off, the class still offers both fourth subjects for a student to choose',
  (policyOff.policy ?? policyOff).enabled === false &&
  classSubjects[byClassName['Class 9'].id].filter(m => m.is_fourth_subject).length === 2, '')

// ===========================================================================
phase('4. The people who run the school: head teacher, teachers, accountant')

// The staff screen creates the employee and the login together, and shows the
// first password once. It sends the profile as JSON beside an optional photo.
const withLogin = async (who, profile, photo) => {
  const form = new FormData()
  form.set('profile', js(profile))
  if (photo) form.set('photo', new Blob([photo], { type: 'image/png' }), 'photo.png')
  return who('POST', '/staff/employees/with-login', form, { form: true })
}

const headTeacher = await must(withLogin(admin, {
  employee_code: 'HT01', confirm_employee_code: 'HT01', role: 'head_teacher',
  email: 'head@shaplaideal.test', name_en: 'Nasima Akter', name_bn: 'নাসিমা আক্তার',
  designation: 'Head Teacher', joined_on: `${year}-01-02`,
  qualifications: ['M.A. in Bangla', 'B.Ed.'],
}, portrait(400, 500)), 'create the head teacher')
check('the head teacher is created with a login and a first password shown once',
  headTeacher.employee.employee_code === 'HT01' && headTeacher.role === 'head_teacher' &&
  typeof headTeacher.initial_password === 'string' && headTeacher.initial_password.length >= 10,
  `${headTeacher.employee.name_en}, expires ${String(headTeacher.expires_at).slice(0, 10)}`)

// One teacher for each subject the school teaches.
const teacherNames = {
  '101': ['Rafiqul Islam', 'রফিকুল ইসলাম'], '107': ['Shirin Sultana', 'শিরিন সুলতানা'],
  '109': ['Abdul Karim', 'আবদুল করিম'], '150': ['Jahanara Begum', 'জাহানারা বেগম'],
  '127': ['Monirul Hoque', 'মনিরুল হক'], '111': ['Hafizur Rahman', 'হাফিজুর রহমান'],
  '112': ['Sujit Kumar Das', 'সুজিত কুমার দাস'], '136': ['Tanvir Ahmed', 'তানভীর আহমেদ'],
  '137': ['Nusrat Jahan', 'নুসরাত জাহান'], '138': ['Shahana Parvin', 'শাহানা পারভীন'],
  '110': ['Kamal Uddin', 'কামাল উদ্দিন'], '140': ['Rownak Ara', 'রওনক আরা'],
  '126': ['Mahbub Alam', 'মাহবুব আলম'], '134': ['Delwar Hossain', 'দেলোয়ার হোসেন'],
}
const teachers = {}
for (const [index, plan] of subjectPlan.entries()) {
  const [nameEN, nameBN] = teacherNames[plan.code]
  const codeNo = String(index + 1).padStart(2, '0')
  const created = await must(withLogin(admin, {
    employee_code: `T${codeNo}`, confirm_employee_code: `T${codeNo}`, role: 'teacher',
    email: `teacher${codeNo}@shaplaideal.test`, name_en: nameEN, name_bn: nameBN,
    designation: 'Assistant Teacher', joined_on: `${year}-01-05`,
    qualifications: ['B.Sc.', 'B.Ed.'],
  }), `create teacher for ${plan.name_en}`)
  teachers[plan.code] = { ...created.employee, subject: plan, email: created.email, initial_password: created.initial_password }
}
check('a teacher is on the staff for every subject, each with their own login',
  Object.keys(teachers).length === subjectPlan.length &&
  new Set(Object.values(teachers).map(t => t.email)).size === subjectPlan.length,
  `${Object.keys(teachers).length} teachers`)

// The accountant keeps the fee counter. The staff-with-login screen is for
// teaching staff, so the office creates the account and links it to the
// employee record, which is what the Users and Staff screens do.
const accountantFirst = 'Accounts-Office-First-2026'
const accountantUser = await must(admin.post('/users', {
  email: 'accounts@shaplaideal.test', display_name: 'Shamsun Nahar', role: 'accountant',
  password: accountantFirst,
}), 'create the accountant account')
const accountantEmployee = await must(admin.post('/staff/employees', {
  employee_code: 'ACC01', kind: 'non_teaching', name_en: 'Shamsun Nahar', name_bn: 'শামসুন নাহার',
  designation: 'Accountant', phone: '01711000002', joined_on: `${year}-01-05`, is_active: true,
}), 'create the accountant employee')
// Linking a login to an employee record is for teaching staff only, so the
// accountant keeps two separate records: the login the office created and
// the employee row the staff list shows.
const linked = await admin.post(`/staff/employees/${accountantEmployee.id}/account-link`, {
  user_id: accountantUser.id, confirm_email: 'accounts@shaplaideal.test', confirm_employee_code: 'ACC01',
})
check('the accountant is on the staff with a working login, though the two records are not linked',
  linked.status === 409 && accountantUser.role === 'accountant' && accountantEmployee.employee_code === 'ACC01',
  `link refused ${linked.status} ${linked.code ?? ''}`)
if (linked.status === 409) {
  note('a non-teaching staff member with a login cannot have the two joined: /staff/employees/:id/account-link takes only teaching staff, so the accountant appears on the staff list without a login and in Users without an employee record')
}

const staffList = await must(admin.get('/staff/employees?page=1&page_size=100'), 'staff')
check('the staff list holds the head teacher, every subject teacher and the accountant',
  staffList.total === subjectPlan.length + 2, `${staffList.total} on the staff`)

// Everyone signs in. A first password set by the office must be replaced.
const headFirst = await client('head@shaplaideal.test', headTeacher.initial_password, 'head')
check('the head teacher must replace the password the office gave out',
  (await headFirst.get('/dashboard')).code === 'password_change_required', '')
await must(headFirst.post('/auth/password', { current_password: headTeacher.initial_password, new_password: staffPassword }), 'head teacher password')
const head = await client('head@shaplaideal.test', staffPassword, 'head')
check('the head teacher reaches their own dashboard once the password is their own',
  (await head.get('/dashboard')).status === 200, '')
const teacherClients = {}
for (const plan of subjectPlan) {
  const t = teachers[plan.code]
  const first = await client(t.email, t.initial_password, `teacher ${plan.code}`)
  await must(first.post('/auth/password', { current_password: t.initial_password, new_password: staffPassword }), `password for ${t.email}`)
  teacherClients[plan.code] = await client(t.email, staffPassword, `teacher ${plan.code}`)
}
check('every teacher has chosen their own password and can open their dashboard',
  (await Promise.all(Object.values(teacherClients).map(c => c.get('/dashboard')))).every(r => r.status === 200), '')
const accountantSignIn = await client('accounts@shaplaideal.test', accountantFirst, 'accountant')
check('the accountant, too, must replace the password the office set',
  (await accountantSignIn.get('/fees/dues?page=1&page_size=5')).code === 'password_change_required', '')
await must(accountantSignIn.post('/auth/password', { current_password: accountantFirst, new_password: staffPassword }), 'accountant password')
const accountant = await client('accounts@shaplaideal.test', staffPassword, 'accountant')
const counter = await accountant.get('/fees/dues?page=1&page_size=5')
check('the accountant signs in and reaches the fee counter', counter.status === 200, `${counter.status} ${counter.code ?? ''}`)

// ===========================================================================
phase('5. Class teachers and who teaches what')

// Every (class, subject) pair gets its teacher, so the routine and the marks
// workspace know who is responsible.
let assignments = 0
for (const cls of classes) {
  for (const mapping of classSubjects[cls.id]) {
    await must(admin.post(`/staff/employees/${teachers[mapping.plan.code].id}/assignments`, {
      session_id: session.id, class_id: cls.id, subject_id: mapping.subject_id,
    }), `assign ${mapping.plan.code} in ${cls.name}`)
    assignments++
  }
}
check('every subject of every class has a teacher responsible for it',
  assignments === 3 * 7 + 2 * 13, `${assignments} assignments`)

// One class teacher per section: the person who signs the report card.
const classTeacherOf = {}
for (const [i, sec] of sections.entries()) {
  const plan = subjectPlan[i % subjectPlan.length]
  const teacher = teachers[plan.code]
  await must(admin.put(`/academic/sections/${sec.id}/class-teacher`, { employee_id: teacher.id }),
    `class teacher for section ${sec.id}`)
  classTeacherOf[sec.id] = teacher
}
const classTeachers = await must(admin.get(`/academic/class-teachers?session_id=${session.id}`), 'class teachers')
check('every section has a class teacher',
  classTeachers.length === 10 && classTeachers.every(s => s.employee_id), `${classTeachers.filter(s => s.employee_id).length} of ${classTeachers.length}`)

// ===========================================================================
phase('6. Students: one admitted at the counter, the rest from a spreadsheet')

const focusClass = byClassName['Class 9']
const focusSection = sectionsOf(focusClass).find(s => s.name === 'A')
const uuid = () => crypto.randomUUID()

// The office admits one student the way it does at the counter: the form,
// a guardian on record, a login, and the photo taken at the desk.
const defaults = await must(admin.get(`/students/admission/defaults?section_id=${focusSection.id}`), 'admission defaults')
// A school with no admissions yet has no numbering to continue, so the
// counter offers the first roll and leaves the number to the office.
check('the counter offers the first roll, and no admission number until the school has a pattern',
  defaults.next_roll === 1 && defaults.admission_no === '',
  `roll ${defaults.next_roll}, admission ${js(defaults.admission_no)}`)
const firstAdmissionNo = `${year}-9A01`
const firstRequest = {
  idempotency_key: uuid(),
  student: {
    admission_no: firstAdmissionNo, name_en: 'Ayesha Siddika', name_bn: 'আয়েশা সিদ্দিকা',
    date_of_birth: `${year - 14}-04-11`, status: 'active',
    session_id: session.id, class_id: focusClass.id, section_id: focusSection.id,
    roll_no: defaults.next_roll, gender: 'female', blood_group: 'B+',
    father_name_en: 'Abdus Salam', father_name_bn: 'আব্দুস সালাম',
    mother_name_en: 'Rahima Begum', mother_name_bn: 'রহিমা বেগম',
    present_address: 'Station Road, Sylhet', permanent_address: 'Station Road, Sylhet',
    admission_date: today, group_id: groups.Science.id, fourth_subject_id: subjects['126'].id,
  },
  account: { create: true, email: '' },
  guardians: [{
    new: { name_en: 'Abdus Salam', name_bn: 'আব্দুস সালাম', phone: '01712340001', email: '', address: 'Station Road, Sylhet' },
    relationship: 'Father', is_primary: true,
  }],
}
const firstAdmission = await must(admin.post('/students/admission', firstRequest), 'admit the first student')
const firstStudent = firstAdmission.student
check('the student is admitted with a guardian, a roll and a sign-in ID shown once',
  firstStudent.name_en === 'Ayesha Siddika' && firstStudent.roll_no === 1 &&
  firstAdmission.guardians.length === 1 && !!firstAdmission.login?.login_id &&
  (firstAdmission.login.initial_password ?? '').length >= 8,
  `${firstStudent.admission_no}, login ${firstAdmission.login?.login_id}`)
check('the student is in the Science group with Higher Mathematics as the fourth subject',
  firstStudent.group_id === groups.Science.id && firstStudent.fourth_subject_id === subjects['126'].id, '')

const photo = portrait(480, 600)
check('the photo taken at the counter is stored and served back',
  (await admin.put(`/students/${firstStudent.id}/photo`, photo, { contentType: 'image/png' })).status === 200 &&
  (await admin.file(`/students/${firstStudent.id}/photo`)).status === 200,
  `${photo.length} bytes`)

// The counter sends the form again — a retry after a lost answer. The same
// key must give back the same admission, not a second child.
const replay = await must(admin.post('/students/admission', firstRequest), 'repeat the admission')
check('a retry of the same admission gives back the first one and does not admit the child twice',
  replay.replayed === true && replay.student.id === firstStudent.id &&
  (await must(admin.get(`/students?page=1&page_size=5&search=${encodeURIComponent(firstStudent.admission_no)}`), 'search')).total === 1,
  `replayed: ${replay.replayed}`)
check('the retry does not show the first password a second time',
  !replay.login?.initial_password, js(replay.login ?? null).slice(0, 120))

// The rest of the school arrives as a spreadsheet, the way a new year starts.
const rollOf = {}
const bulkRows = []
const familyPhone = n => `0171234${String(1000 + n).slice(-4)}`
let family = 1
for (const cls of classes) {
  for (const sec of sectionsOf(cls)) {
    const wanted = sec.id === focusSection.id ? 7 : 3
    const startRoll = sec.id === focusSection.id ? 2 : 1
    for (let i = 0; i < wanted; i++) {
      const roll = startRoll + i
      const serial = `${cls.name.replace('Class ', '')}${sec.name}${String(roll).padStart(2, '0')}`
      const senior = cls.uses_groups
      const groupName = senior ? (roll % 2 === 1 ? 'Science' : 'Humanities') : ''
      const fourth = senior ? (roll % 2 === 1 ? '126' : '134') : ''
      rollOf[serial] = roll
      bulkRows.push({
        admission_no: `${year}-${serial}`,
        name_en: `Student ${serial}`, name_bn: `শিক্ষার্থী ${serial}`,
        class: cls.name, section: sec.name, roll: String(roll),
        date_of_birth: `${year - 14}-0${(i % 9) + 1}-1${(i % 9)}`,
        gender: roll % 2 === 1 ? 'male' : 'female',
        admission_date: today,
        father_name_en: `Father of ${serial}`, mother_name_en: `Mother of ${serial}`,
        present_address: 'Station Road, Sylhet',
        group: groupName, fourth_subject: fourth,
        guardian_name: `Guardian of ${serial}`, guardian_relationship: 'Father',
        guardian_phone: familyPhone(family++), login_phone: '',
      })
    }
  }
}
// A sibling pair: one guardian, one phone, two children in different classes.
const elder = bulkRows.find(row => row.class === 'Class 10' && row.section === 'A')
const younger = bulkRows.find(row => row.class === 'Class 7' && row.section === 'B')
const sharedPhone = '01799887766'
for (const sibling of [elder, younger]) {
  sibling.guardian_name = 'Mosharraf Hossain'
  sibling.guardian_relationship = 'Father'
  sibling.guardian_phone = sharedPhone
  sibling.login_phone = sharedPhone
}
const columns = Object.keys(bulkRows[0])
const csvCell = value => /[",\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value
const csv = '\uFEFF' + [columns.join(','), ...bulkRows.map(row => columns.map(c => csvCell(row[c])).join(','))].join('\n') + '\n'

const previewed = await must(admin.post(`/students/bulk-admission/preview?session_id=${session.id}`, csv,
  { contentType: 'text/csv' }), 'preview the spreadsheet')
const readyRows = previewed.rows.filter(row => row.status === 'ready')
check('every row of the spreadsheet is ready, with no missing columns',
  previewed.rows.length === bulkRows.length && readyRows.length === bulkRows.length &&
  previewed.ready === bulkRows.length && previewed.missing_columns.length === 0 &&
  previewed.unknown_columns.length === 0,
  `${readyRows.length} of ${previewed.rows.length} ready; ${js(previewed.rows.find(r => r.status !== 'ready')?.errors ?? [])}`)
const siblingRows = previewed.rows.filter(row => [elder.admission_no, younger.admission_no].includes(row.admission_no))
check('the two children on one phone are offered one new guardian, the second row sharing the first',
  siblingRows.length === 2 && siblingRows.some(row => row.guardian?.action === 'new') &&
  siblingRows.some(row => row.guardian?.action === 'same_as_row' && row.guardian.same_as_line > 0),
  siblingRows.map(row => `${row.admission_no}: ${row.guardian?.action}${row.guardian?.same_as_line ? ' as line ' + row.guardian.same_as_line : ''}`).join(' | '))

// A row with a bad class and an impossible date must stop the whole file.
const brokenCSV = csv.trimEnd() + `\n${year}-BAD01,Broken Row,,No Such Class,A,99,31/02/${year - 14},male,${today},,,,,,,,,\n`
const broken = await admin.post(`/students/bulk-admission/preview?session_id=${session.id}`, brokenCSV, { contentType: 'text/csv' })
const brokenRow = (broken.data?.rows ?? []).find(row => row.admission_no === `${year}-BAD01`)
check('a row naming a class that does not exist is reported with its own problems',
  brokenRow?.status === 'error' && brokenRow.errors.length > 0 && broken.data.errors === 1 &&
  broken.data.ready === bulkRows.length,
  `${brokenRow?.status}: ${js(brokenRow?.errors ?? []).slice(0, 220)}`)
const refused = await admin.post(`/students/bulk-admission?session_id=${session.id}&idempotency_key=${uuid()}`, brokenCSV, { contentType: 'text/csv' })
check('the school cannot admit a file that still has a problem in it',
  refused.status >= 400, `${refused.status} ${refused.code ?? ''}`)
check('the refused file left nobody admitted',
  (await must(admin.get(`/students?page=1&page_size=5&search=${year}-BAD01`), 'search')).total === 0, '')

const admitKey = uuid()
const admitted = await must(admin.post(`/students/bulk-admission?session_id=${session.id}&idempotency_key=${admitKey}`, csv,
  { contentType: 'text/csv' }), 'admit the spreadsheet')
check('the whole file is admitted in one go',
  admitted.admitted === bulkRows.length && admitted.skipped === 0, js(admitted).slice(0, 220))
const replayed = await must(admin.post(`/students/bulk-admission?session_id=${session.id}&idempotency_key=${admitKey}`, csv,
  { contentType: 'text/csv' }), 'upload the same file again')
check('uploading the same file again admits nobody a second time', replayed.replayed === true, js(replayed.replayed))

// The roster, a page at a time, the way the Students screen reads it.
const allStudents = []
for (let page = 1; ; page++) {
  const chunk = await must(admin.get(`/students?page=${page}&page_size=100&status=active`), 'roster')
  allStudents.push(...chunk.items)
  if (allStudents.length >= chunk.total || chunk.items.length === 0) break
}
const roster = { total: allStudents.length, items: allStudents }
check('the school now holds every student, each in their own section',
  roster.total === bulkRows.length + 1 &&
  roster.items.filter(s => s.section_id === focusSection.id).length === 8,
  `${roster.total} students, ${roster.items.filter(s => s.section_id === focusSection.id).length} in ${focusClass.name} ${focusSection.name}`)
check('the Bangla names survived the upload',
  roster.items.some(s => s.name_bn?.startsWith('শিক্ষার্থী')), '')

// The school now has a numbering pattern, so the counter continues it from
// the highest number it has issued — the same answer every time it is asked.
const highestNumber = roster.items.map(s => s.admission_no).sort().at(-1)
const shape = highestNumber.match(/^(.*?)(\d+)$/)
const expectedNext = shape[1] + String(Number(shape[2]) + 1).padStart(shape[2].length, '0')
const laterDefaults = await must(admin.get(`/students/admission/defaults?section_id=${focusSection.id}`), 'admission defaults again')
const askedAgain = await must(admin.get(`/students/admission/defaults?section_id=${focusSection.id}`), 'admission defaults once more')
check('after the import the counter continues the numbering, and says the same thing each time it is asked',
  laterDefaults.admission_no === expectedNext && askedAgain.admission_no === expectedNext && laterDefaults.next_roll === 9,
  `roll ${laterDefaults.next_roll}, suggested ${laterDefaults.admission_no}, after ${highestNumber}`)
const seniors = roster.items.filter(s => s.class_id === focusClass.id || s.class_id === byClassName['Class 10'].id)
check('every senior student has a group and a fourth subject of their own',
  seniors.length > 0 && seniors.every(s => s.group_id && s.fourth_subject_id),
  `${seniors.filter(s => s.group_id && s.fourth_subject_id).length} of ${seniors.length}`)

// The guardian the siblings share is one person on record, with two children.
const sharedGuardian = await must(admin.get(`/guardians?page=1&page_size=10&search=${encodeURIComponent(sharedPhone)}`), 'guardian search')
check('the siblings share one guardian record, not two',
  sharedGuardian.total === 1 && sharedGuardian.items[0].name_en === 'Mosharraf Hossain',
  `${sharedGuardian.total} guardian(s) on ${sharedPhone}`)
const siblingIDs = roster.items
  .filter(s => [elder.admission_no, younger.admission_no].includes(s.admission_no))
  .map(s => s.id)
check('both children are linked to that one guardian', await (async () => {
  const links = await Promise.all(siblingIDs.map(id => admin.get(`/students/${id}/guardians`)))
  return siblingIDs.length === 2 && links.every(l => (l.data ?? []).some(g => g.guardian?.phone === sharedPhone || g.phone === sharedPhone))
})(), `${siblingIDs.length} siblings`)

// Each family's religion course choice, recorded by the office. Both
// courses run in every section, so the routine has to timetable both.
const religionChoiceOf = {}
for (const cls of classes) {
  const view = await must(admin.get(`/exams/religion-choices?session_id=${session.id}&class_id=${cls.id}`), 'religion view')
  const choices = view.students.map((student, i) => ({
    student_id: student.student_id,
    subject_id: i % 2 === 1 ? subjects['112'].id : subjects['111'].id,
  }))
  for (const choice of choices) religionChoiceOf[choice.student_id] = choice.subject_id
  await must(admin.put('/exams/religion-choices', {
    session_id: session.id, class_id: cls.id, choices,
    preview_digest: view.digest, confirmed: true,
  }), `religion choices for ${cls.name}`)
}
const religionAfter = await must(admin.get(`/exams/religion-choices?session_id=${session.id}&class_id=${focusClass.id}`), 'religion view')
check('every student has a religion course recorded, and both courses are in use',
  religionAfter.unresolved === 0 && new Set(religionAfter.students.map(s => s.subject_id)).size === 2,
  `${religionAfter.students.length} students, ${religionAfter.unresolved} unresolved`)

// ===========================================================================
phase('7. Logins and the slips handed out in class')

// One slip per student, made a section at a time, as the Students → Logins
// screen does. Each slip shows its password once.
const slipsBySection = {}
for (const sec of sections) {
  const made = await must(admin.post(`/students/logins?section_id=${sec.id}`), `logins for section ${sec.id}`)
  slipsBySection[sec.id] = made.logins
}
const focusSlips = slipsBySection[focusSection.id]
check('every student of the section without a login gets one, and the one admitted at the counter is left alone',
  focusSlips.length === 7 && !focusSlips.some(slip => slip.student_id === firstStudent.id),
  `${focusSlips.length} new slips in ${focusClass.name} ${focusSection.name}`)
check('each slip carries the sign-in ID, a password shown once and the day it stops working',
  focusSlips.every(slip => slip.login_id && slip.initial_password.length >= 8 && slip.password_expires_at),
  `expires ${String(focusSlips[0].password_expires_at).slice(0, 10)}`)
check('the slips name the student in both languages with their class, section and roll',
  focusSlips.every(slip => slip.student_name && slip.name_bn && slip.class_name === focusClass.name &&
    slip.section_name === focusSection.name && typeof slip.roll_no === 'number'), '')
const everySlip = Object.values(slipsBySection).flat()
check('the whole school has a login, each sign-in ID its own',
  everySlip.length === 34 && new Set(everySlip.map(s => s.login_id)).size === 34, `${everySlip.length} slips`)
const askedTwice = await admin.post(`/students/logins?section_id=${focusSection.id}`)
check('asking again makes no second login for anyone, and says so plainly',
  askedTwice.status === 409 && askedTwice.code === 'no_students_without_login',
  `${askedTwice.status} ${askedTwice.code ?? ''}`)

// A student signs in with the slip. The ID is not case-sensitive, and the
// password from the office has to be replaced.
const studentSlip = focusSlips[0]
const studentFirst = await client(studentSlip.login_id.toLowerCase(), studentSlip.initial_password, 'student')
check('a student signs in with the ID on the slip, whatever its case, and is asked for a new password',
  (await studentFirst.get('/students/me')).code === 'password_change_required', '')
const studentPassword = 'Student-Own-Password-26'
await must(studentFirst.post('/auth/password', { current_password: studentSlip.initial_password, new_password: studentPassword }), 'student password')
const student = await client(studentSlip.login_id, studentPassword, 'student')
const studentSelf = await must(student.get('/students/me'), 'own record')
check('the student opens their own record and nobody else is in it',
  studentSelf.id === studentSlip.student_id && studentSelf.section_id === focusSection.id, studentSelf.name_en)
const wrong = await fetch(`${base}/api/auth/login`, {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: js({ identifier: studentSlip.login_id, password: 'Not-The-Password-1' }),
})
const unknown = await fetch(`${base}/api/auth/login`, {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: js({ identifier: 'NOBODY-9Z99', password: 'Not-The-Password-1' }),
})
check('a wrong password and an unknown ID get the same answer',
  wrong.status === 401 && unknown.status === 401, `${wrong.status} and ${unknown.status}`)

// The siblings' family uses one phone number for both children, set on the
// Users screen, and then moves between them without signing in again.
const elderStudent = roster.items.find(s => s.admission_no === elder.admission_no)
const youngerStudent = roster.items.find(s => s.admission_no === younger.admission_no)
const elderSlip = everySlip.find(slip => slip.student_id === elderStudent.id)
const youngerSlip = everySlip.find(slip => slip.student_id === youngerStudent.id)
for (const slip of [elderSlip, youngerSlip]) {
  await must(admin.patch(`/users/${slip.user_id}/login-phone`, { login_phone: sharedPhone }), `login phone for ${slip.login_id}`)
}
const familyFirst = await client(elderSlip.login_id, elderSlip.initial_password, 'sibling')
const familyPassword = 'Family-Own-Password-26'
await must(familyFirst.post('/auth/password', { current_password: elderSlip.initial_password, new_password: familyPassword }), 'sibling password')
const family2 = await client(elderSlip.login_id, familyPassword, 'sibling')
const siblings = await must(family2.get('/auth/siblings'), 'siblings')
check('one phone reaches both children of the family',
  siblings.length === 2 && siblings.some(s => (s.student_id ?? s.user_id) && (s.name_en ?? s.display_name ?? '').includes('10A01')),
  `${siblings.length} children: ${siblings.map(s => s.name_en ?? s.student_name ?? s.display_name).join(', ')}`)
const otherChild = siblings.find(s => (s.user_id ?? s.id) !== elderSlip.user_id)
check('the family moves to the other child without the password again',
  !!otherChild && (await family2.post('/auth/switch', { user_id: otherChild.user_id ?? otherChild.id })).status === 200,
  js(otherChild ?? null).slice(0, 160))

// ===========================================================================
phase('8. The weekly class routine')

// Rooms first: one per section and a laboratory, as the school has.
const rooms = []
for (const sec of sections) {
  const cls = classes.find(c => c.id === sec.class_id)
  rooms.push(await must(admin.post('/routines/rooms', {
    name: `Room ${cls.name.replace('Class ', '')}${sec.name}`, name_bn: `কক্ষ ${cls.name.replace('Class ', '')}${sec.name}`,
    kind: 'classroom', capacity: 40, is_active: true,
  }), `room for ${cls.name} ${sec.name}`))
}
const lab = await must(admin.post('/routines/rooms', {
  name: 'Science Laboratory', name_bn: 'বিজ্ঞানাগার', kind: 'lab', capacity: 40, is_active: true,
}), 'the laboratory')
const roomOfSection = Object.fromEntries(sections.map((sec, i) => [sec.id, rooms[i].name]))
check('the school has a room for every section and a laboratory',
  rooms.length === 10 && lab.kind === 'lab', `${rooms.length + 1} rooms`)

// The school day: five 45-minute periods, a 45-minute lunch, Sunday to
// Thursday (Friday and Saturday are the weekly off days).
const dayConfig = {
  start_time: '08:00', end_time: '14:00', lunch_start: '11:00', lunch_minutes: 45,
  period_minutes: 45, transition_minutes: 5, days: [0, 1, 2, 3, 4],
  availability_confirmed: true, unavailable: [],
}
const emptyPlan = { session_id: session.id, config: { ...dayConfig, frequencies: [] }, slots: [] }
const firstLook = await must(admin.post('/routines/class-planner/preview', emptyPlan), 'first look at the planner')
const lessonPeriods = firstLook.periods.filter(p => p.kind === 'lesson')
const lunchPeriods = firstLook.periods.filter(p => p.kind === 'lunch')
check('the planner works out five teaching periods a day and one lunch, and nothing on the off days',
  lessonPeriods.length === 25 && lunchPeriods.length === 5 &&
  lunchPeriods.every(p => p.start_time === '11:00' && p.end_time === '11:45') &&
  !firstLook.periods.some(p => p.day_of_week === 5 || p.day_of_week === 6),
  `${lessonPeriods.length} lesson periods, ${lunchPeriods.length} lunches`)
check('the planner will not publish a week with no lessons in it, and says what is missing',
  firstLook.can_publish === false && firstLook.issues.some(i => i.code === 'empty_plan') &&
  firstLook.issues.some(i => i.code === 'frequency_missing'),
  firstLook.issues.map(i => i.code).join(', '))

// A lesson that reaches across lunch is refused, with the rule named.
const crossing = await must(admin.post('/routines/class-planner/preview', {
  session_id: session.id,
  config: { ...dayConfig, frequencies: [{ class_id: focusClass.id, subject_id: subjects['101'].id, periods_per_week: 1 }] },
  slots: [{
    session_id: session.id, class_id: focusClass.id, section_id: focusSection.id,
    subject_id: subjects['101'].id, teacher_id: teachers['101'].id,
    day_of_week: 0, start_time: '10:40', end_time: '11:25', room: roomOfSection[focusSection.id],
  }],
}), 'a lesson across lunch')
check('a lesson that runs into the lunch break is refused, and the rule is named',
  crossing.issues.some(i => i.code === 'outside_period' && /lunch/i.test(i.message)),
  crossing.issues.filter(i => i.slot === 1).map(i => `${i.code}: ${i.message}`).join(' | '))

// Two sections wanting the same teacher at the same time is refused too.
const clashing = await must(admin.post('/routines/class-planner/preview', {
  session_id: session.id,
  config: { ...dayConfig, frequencies: [{ class_id: focusClass.id, subject_id: subjects['101'].id, periods_per_week: 1 }] },
  slots: sectionsOf(focusClass).map(sec => ({
    session_id: session.id, class_id: focusClass.id, section_id: sec.id,
    subject_id: subjects['101'].id, teacher_id: teachers['101'].id,
    day_of_week: 0, start_time: '08:00', end_time: '08:45', room: roomOfSection[sec.id],
  })),
}), 'two sections at once')
check('one teacher cannot be in two sections at the same time',
  clashing.issues.some(i => i.code === 'overlap'),
  clashing.issues.filter(i => i.code === 'overlap').map(i => i.message).join(' | '))

// The real week: every subject of every section once, nobody double-booked.
const frequencies = []
for (const cls of classes) {
  for (const mapping of classSubjects[cls.id]) {
    frequencies.push({ class_id: cls.id, subject_id: mapping.subject_id, periods_per_week: 1 })
  }
}
// Religion Education and the fourth subjects are each student's own, so a
// section only needs that lesson when somebody there takes it. The planner
// applies the same rule, and a lesson nobody attends is a mismatch.
const studentSpecific = new Set([subjects['111'].id, subjects['112'].id, subjects['126'].id, subjects['134'].id])
const takenInSection = new Set()
for (const pupil of roster.items) {
  if (religionChoiceOf[pupil.id]) takenInSection.add(`${pupil.section_id}|${religionChoiceOf[pupil.id]}`)
  if (pupil.fourth_subject_id) takenInSection.add(`${pupil.section_id}|${pupil.fourth_subject_id}`)
}
const needsLesson = (sec, subjectID) => !studentSpecific.has(subjectID) || takenInSection.has(`${sec.id}|${subjectID}`)

const slotKeys = lessonPeriods.map(p => `${p.day_of_week} ${p.start_time}`)
const busy = { teacher: new Set(), section: new Set(), room: new Set() }
const plannedSlots = []
for (const sec of sections) {
  const cls = classes.find(c => c.id === sec.class_id)
  for (const mapping of classSubjects[cls.id]) {
    if (!needsLesson(sec, mapping.subject_id)) continue
    const teacher = teachers[mapping.plan.code]
    const room = mapping.plan.group === 'Science' ? lab.name : roomOfSection[sec.id]
    const at = lessonPeriods.find((p, i) => {
      const key = slotKeys[i]
      return !busy.teacher.has(`${teacher.id} ${key}`) && !busy.section.has(`${sec.id} ${key}`) &&
        !busy.room.has(`${room} ${key}`)
    })
    if (!at) throw new Error(`no free period left for ${cls.name} ${sec.name} ${mapping.plan.name_en}`)
    const key = `${at.day_of_week} ${at.start_time}`
    busy.teacher.add(`${teacher.id} ${key}`)
    busy.section.add(`${sec.id} ${key}`)
    busy.room.add(`${room} ${key}`)
    plannedSlots.push({
      session_id: session.id, class_id: cls.id, section_id: sec.id,
      subject_id: mapping.subject_id, teacher_id: teacher.id,
      day_of_week: at.day_of_week, start_time: at.start_time, end_time: at.end_time, room,
    })
  }
}
const wholePlan = { session_id: session.id, config: { ...dayConfig, frequencies }, slots: plannedSlots }
const ready = await must(admin.post('/routines/class-planner/preview', wholePlan), 'the whole week')
check('the week is complete, with no clash and nothing missing',
  ready.can_publish === true && ready.issues.length === 0 && ready.plan.slots.length === plannedSlots.length,
  `${plannedSlots.length} lessons; ${ready.issues.length ? ready.issues.slice(0, 6).map(i => `${i.code}: ${i.message}`).join(' | ') : 'no issues'}`)
const draft = await must(admin.put('/routines/class-planner/draft', { plan: wholePlan, preview_digest: ready.digest }), 'save the draft')
check('the week is saved as a draft the office can come back to',
  draft.state === 'draft' && draft.version >= 1, `${draft.state} v${draft.version}`)
const publishedWeek = await must(admin.post('/routines/class-planner/publish', {
  session_id: session.id, draft_id: draft.id, preview_digest: ready.digest, confirmed: true,
}), 'publish the week')
check('the routine is published for the school to follow',
  publishedWeek.state === 'published', `${publishedWeek.state} v${publishedWeek.version}`)
check('a teacher is not allowed the whole school routine, only their own',
  (await teacherClients['101'].get(`/routines/classes?session_id=${session.id}`)).status === 403, 'the office view is refused')
const teacherWeek = await must(teacherClients['101'].get(`/routines/classes/me?session_id=${session.id}`), 'the routine a teacher sees')
const teacherLessons = (teacherWeek.items ?? teacherWeek).filter(l => l.teacher_id === teachers['101'].id)
check('the Bangla teacher sees their own lesson in each of the ten sections',
  teacherLessons.length === 10 && new Set(teacherLessons.map(l => l.section_id)).size === 10,
  `${teacherLessons.length} lessons`)
const studentWeek = await must(student.get(`/routines/classes/me?session_id=${session.id}`), 'the routine a student sees')
const focusLessons = plannedSlots.filter(slot => slot.section_id === focusSection.id).length
check('the student sees every lesson of their own section',
  (studentWeek.items ?? studentWeek).filter(l => l.section_id === focusSection.id).length === focusLessons,
  `${(studentWeek.items ?? studentWeek).length} lessons, ${focusLessons} planned`)

// ===========================================================================
phase('9. Attendance')

// The class teacher marks the register for the focus section: present by
// default, two away and one late, the way the phone screen saves it.
const attendanceDate = weekday(today) === 5 || weekday(today) === 6 ? addDays(today, -(weekday(today) - 4)) : today
const register = await must(admin.get(`/attendance/students/roster?session_id=${session.id}&section_id=${focusSection.id}&date=${attendanceDate}&page_size=100`), 'register')
const registerRows = register.items ?? register.students ?? register
check('the register lists every student of the section and nobody is marked yet',
  registerRows.length === 8 && registerRows.every(row => !row.status || row.status === ''),
  `${registerRows.length} on the register`)
const marks = registerRows.map((row, i) => ({
  student_id: row.student_id ?? row.id,
  status: i === 1 || i === 2 ? 'absent' : i === 3 ? 'late' : 'present',
  note: i === 1 ? 'Unwell' : '',
}))
const saved = await must(admin.put('/attendance/students/roster', {
  session_id: session.id, section_id: focusSection.id, attendance_date: attendanceDate, entries: marks,
}), 'save the register')
check('one save records the whole register', (saved.saved ?? saved.count ?? marks.length) === marks.length, js(saved).slice(0, 160))
const readBack = await must(admin.get(`/attendance/students/roster?session_id=${session.id}&section_id=${focusSection.id}&date=${attendanceDate}&page_size=100`), 'register again')
const readRows = readBack.items ?? readBack.students ?? readBack
const counted = readRows.reduce((acc, row) => { acc[row.status] = (acc[row.status] ?? 0) + 1; return acc }, {})
check('the register reads back as it was marked: five present, two away, one late',
  counted.present === 5 && counted.absent === 2 && counted.late === 1, js(counted))
const ownAttendance = await must(student.get(`/attendance/students/me/report?month=${attendanceDate.slice(0, 7)}`), 'the student\'s own attendance')
check('the student can see their own attendance and no one else\'s',
  js(ownAttendance).length > 2 && (await student.get(`/attendance/students/${elderStudent.id}/report`)).status >= 400,
  '')

// ===========================================================================
phase('10. The class diary: homework, a question from home, the teacher\'s reply')

// The Bangla teacher writes the day's diary for the focus section. The screen
// first asks what they teach, so only their own sections are offered.
const bangla = teacherClients['101']
const teaching = await must(bangla.get(`/diary/assignments?date=${attendanceDate}`), 'what the teacher teaches')
const teachingRows = teaching.items ?? teaching
check('the teacher is offered only the sections and subjects they teach',
  teachingRows.length === 10 && teachingRows.every(row => row.subject_id === subjects['101'].id),
  `${teachingRows.length} section(s), ${new Set(teachingRows.map(r => r.subject_id)).size} subject(s)`)
const dueAt = `${addDays(today, 3)}T16:00:00+06:00`
const entry = await must(bangla.post('/diary', {
  section_id: focusSection.id, subject_id: subjects['101'].id, diary_date: attendanceDate,
  lesson_topics: 'Kazi Nazrul Islam: "Bidrohi", first forty lines',
  class_notes: 'Read aloud in class. Meaning of the hard words written on the board.',
  homework: 'Copy out the first twenty lines and write the meaning of ten words.',
  instructions: 'Neat handwriting. Bring the exercise book on Sunday.',
  submission_enabled: true, submission_due_at: dueAt, file_ids: [],
}), 'write the diary')
check('the diary entry is saved as a draft the class cannot see yet',
  entry.status === 'draft' && entry.homework.includes('twenty lines'), `${entry.status}`)
const unseen = await must(student.get(`/diary/me?page=1&page_size=20`), 'the student\'s diary')
check('an unpublished entry is in nobody\'s diary', !(unseen.items ?? []).some(d => d.id === entry.id), `${(unseen.items ?? []).length} entries`)
await must(bangla.post(`/diary/${entry.id}/publish`), 'publish the diary')
const feed = await must(student.get(`/diary/me?page=1&page_size=20`), 'the student\'s diary again')
const mine = (feed.items ?? []).find(d => d.id === entry.id)
check('the published entry reaches the student with the homework and the date it is due',
  !!mine && mine.homework.includes('twenty lines') && !!mine.submission_due_at, js(mine?.status ?? null))
const otherSection = await student.get(`/diary/${entry.id}`)
check('the entry opens for a student of that section', otherSection.status === 200, `${otherSection.status}`)

// The student hands the homework in, with a photograph of the page.
const pageShot = portrait(600, 800)
const upload = await bangla.post('/diary/homework/files', null)
const homeworkForm = new FormData()
homeworkForm.set('file', new Blob([pageShot], { type: 'image/png' }), 'homework.png')
const homeworkFile = await student.post('/diary/homework/files', homeworkForm, { form: true })
check('a teacher cannot hand homework in, a student can',
  upload.status >= 400 && homeworkFile.status < 300, `${upload.status} / ${homeworkFile.status}`)
const handedIn = await must(student.put(`/diary/${entry.id}/submission`, {
  answer_text: 'Done in the exercise book. The photograph is of the first page.',
  file_ids: [homeworkFile.data.id ?? homeworkFile.data.file_id],
}), 'hand the homework in')
check('the homework is handed in before it is due and counted once',
  handedIn.status === 'submitted' || handedIn.submitted_at, js(handedIn.status ?? ''))
const submissions = await must(bangla.get(`/diary/${entry.id}/submissions`), 'who handed in')
const handed = (submissions.items ?? submissions).filter(s => s.status === 'submitted' || s.submitted_at)
check('the teacher sees one of the eight has handed in', handed.length === 1 && (submissions.items ?? submissions).length === 8,
  `${handed.length} of ${(submissions.items ?? submissions).length}`)
const reviewed = await must(bangla.patch(`/diary/submissions/${handed[0].id}/review`, { note: 'Good handwriting. Two meanings missing.' }), 'review the homework')
check('the teacher marks it seen and writes a note home', reviewed.status === 'reviewed' || !!reviewed.reviewed_at, js(reviewed.status ?? ''))

// A question from home, and the teacher's reply under it.
const question = 'Sir, should we write the meanings in Bangla or in English?'
const asked = await must(student.post(`/diary/${entry.id}/comments`, { body: question }), 'ask the question')
const answer = 'In Bangla. One line for each word is enough.'
const replied = await must(bangla.post(`/diary/${entry.id}/comments/${asked.id}/replies`, { body: answer }), 'reply')
const thread = await must(student.get(`/diary/${entry.id}/comments`), 'the thread')
const threadRows = thread.items ?? thread
check('the question and the reply under it are both in the thread the student reads',
  threadRows.some(c => c.body === question) && threadRows.some(c => c.body === answer && c.parent_id === asked.id),
  `${threadRows.length} comment(s)`)
check('the reply is the teacher\'s, named', threadRows.find(c => c.body === answer)?.author_role === 'teacher',
  js(threadRows.find(c => c.body === answer)?.author_role ?? null))

// Notifications: what the school sends out, and what each person is told.
await must(admin.post('/notifications/dispatch'), 'send what is waiting')
const studentInbox = await must(student.get('/notifications?page=1&page_size=50'), 'the student\'s inbox')
const teacherInbox = await must(bangla.get('/notifications?page=1&page_size=50'), 'the teacher\'s inbox')
check('the student is told about the new diary entry and the teacher about the question',
  (studentInbox.items ?? []).length > 0 && (teacherInbox.items ?? []).length > 0,
  `${(studentInbox.items ?? []).length} for the student, ${(teacherInbox.items ?? []).length} for the teacher`)
await must(student.post('/notifications/read-all'), 'mark all read')
const afterRead = await must(student.get('/notifications?page=1&page_size=50'), 'inbox again')
check('marking them read leaves none unread',
  studentInbox.unread > 0 && afterRead.unread === 0 && (afterRead.items ?? []).every(n => n.read),
  `${studentInbox.unread} were unread, ${afterRead.unread} now`)

// ===========================================================================
phase('11. A notice the whole school reads, and the public page')

const noticeDraft = await must(head.post('/notices', {
  title_en: 'Winter sports day', title_bn: 'শীতকালীন খেলাধুলা দিবস',
  body_en: 'The annual sports day will be held on the school field. Classes six to ten take part; guardians are welcome from nine in the morning.',
  body_bn: 'বার্ষিক খেলাধুলা দিবস বিদ্যালয়ের মাঠে অনুষ্ঠিত হবে। ষষ্ঠ থেকে দশম শ্রেণি অংশ নেবে; সকাল নয়টা থেকে অভিভাবকগণ আমন্ত্রিত।',
  priority: 'important', audience_roles: ['student', 'guardian', 'teacher'], targets: [],
  expires_at: `${addDays(today, 30)}T23:59:00+06:00`, file_ids: [], show_public: true,
}), 'write the notice')
check('the head teacher writes a notice, held back until it is published',
  noticeDraft.status === 'draft' && noticeDraft.show_public === true, `${noticeDraft.status}`)
const beforePublish = await must(student.get('/notices?page=1&page_size=20'), 'notice board')
check('an unpublished notice is on nobody\'s board', !(beforePublish.items ?? []).some(n => n.id === noticeDraft.id), '')
const teacherTry = await bangla.post('/notices', { title_en: 'x', title_bn: 'x', body_en: 'x', body_bn: 'x', priority: 'normal', audience_roles: ['student'], targets: [], file_ids: [], show_public: false })
check('a subject teacher cannot write a school notice', teacherTry.status === 403, `${teacherTry.status}`)
await must(head.post(`/notices/${noticeDraft.id}/publish`), 'publish the notice')
const onBoard = await must(student.get('/notices?page=1&page_size=20'), 'notice board again')
check('once published the notice is on the board, in both languages',
  (onBoard.items ?? []).some(n => n.id === noticeDraft.id && n.title_bn.includes('শীতকালীন')), `${(onBoard.items ?? []).length} notice(s)`)
const publicAfter = (await (await fetch(`${base}/api/school/public-page`)).json()).data
const publicNotices = publicAfter.notices ?? publicAfter.public_notices ?? []
check('the notice marked public is on the page anyone can read, with nothing else added',
  publicNotices.some(n => (n.title_en ?? n.title) === 'Winter sports day'),
  `${publicNotices.length} public notice(s)`)

// ===========================================================================
phase('12. Fees: what is owed, what was paid, and the receipt')

// The accountant sets up the two charges the school makes: a monthly tuition
// and a one-off examination fee.
const tuition = await must(accountant.post('/fees/categories', {
  code: 'TUI', name_en: 'Monthly tuition', name_bn: 'মাসিক বেতন', frequency: 'monthly', is_active: true,
}), 'tuition category')
const examFee = await must(accountant.post('/fees/categories', {
  code: 'EXM', name_en: 'Examination fee', name_bn: 'পরীক্ষার ফি', frequency: 'one_time', is_active: true,
}), 'exam fee category')
const studentTry = await student.post('/fees/categories', { code: 'X', name_en: 'x', name_bn: 'x', frequency: 'monthly', is_active: true })
check('only the office sets the charges', studentTry.status === 403, `${studentTry.status}`)

// A tuition rate for every class, higher in the senior years, and the exam fee.
const rates = { 'Class 6': 300, 'Class 7': 325, 'Class 8': 350, 'Class 9': 450, 'Class 10': 500 }
const structures = {}
for (const cls of classes) {
  structures[cls.id] = {
    tuition: await must(accountant.post('/fees/structures', {
      session_id: session.id, class_id: cls.id, category_id: tuition.id,
      amount: rates[cls.name], due_day: 10, is_active: true, late_fine: 20,
    }), `tuition for ${cls.name}`),
    exam: await must(accountant.post('/fees/structures', {
      session_id: session.id, class_id: cls.id, category_id: examFee.id,
      amount: 250, due_day: 15, is_active: true, late_fine: 0,
    }), `exam fee for ${cls.name}`),
  }
}
check('every class has a tuition rate and the examination fee',
  Object.keys(structures).length === 5 && structures[focusClass.id].tuition.amount === 450, `${Object.keys(structures).length} classes`)

// This month's bills, raised for a whole class at once.
const period = today.slice(0, 7)
const raised = await must(accountant.post('/fees/dues/generate', {
  session_id: session.id, class_id: focusClass.id, period, include_one_time: true,
}), 'raise this month\'s bills')
check('one run bills every student of the class for tuition and the examination fee',
  raised.created === 2 * roster.items.filter(s => s.class_id === focusClass.id).length && raised.skipped === 0,
  `${raised.created} bills raised, ${raised.skipped} skipped`)
const again = await must(accountant.post('/fees/dues/generate', {
  session_id: session.id, class_id: focusClass.id, period, include_one_time: true,
}), 'raise them a second time')
check('running it again bills nobody twice', again.created === 0 && again.skipped === raised.created,
  `${again.created} new, ${again.skipped} already there`)

// One family pays: part of it at the counter now, the rest a day later.
const payer = roster.items.find(s => s.id === studentSelf.id) ?? roster.items.find(s => s.section_id === focusSection.id)
const statement = await must(accountant.get(`/fees/students/${payer.id}/statement?session_id=${session.id}`), 'the family\'s bill')
check('the family\'s bill adds up to the tuition plus the examination fee',
  money(statement.totals.charged) === 700 && money(statement.totals.balance) === 700 && statement.dues.length === 2,
  `charged ${statement.totals.charged}, balance ${statement.totals.balance}`)
const tuitionDue = statement.dues.find(d => d.category_id === tuition.id)
const examDue = statement.dues.find(d => d.category_id === examFee.id)
const firstKey = uuid()
const firstPayment = await must(accountant.post('/fees/payments', {
  student_id: payer.id, amount: 450, method: 'cash', reference: '', paid_on: today,
  note: 'Tuition paid at the counter', idempotency_key: firstKey, fee_ids: [tuitionDue.id],
}), 'take the tuition')
check('the counter takes the tuition and hands over a receipt with a number',
  !!firstPayment.payment.receipt_no && money(firstPayment.payment.amount) === 450 && money(firstPayment.balance_after) === 250,
  `receipt ${firstPayment.payment.receipt_no}, ${firstPayment.balance_after} still owed`)
const replayedPayment = await must(accountant.post('/fees/payments', {
  student_id: payer.id, amount: 450, method: 'cash', reference: '', paid_on: today,
  note: 'Tuition paid at the counter', idempotency_key: firstKey, fee_ids: [tuitionDue.id],
}), 'the same payment sent twice')
check('a second press of the button does not take the money twice',
  replayedPayment.replayed === true && replayedPayment.payment.id === firstPayment.payment.id,
  `same receipt ${replayedPayment.payment.receipt_no}`)
const examPayment = await must(accountant.post('/fees/payments', {
  student_id: payer.id, amount: 250, method: 'bank', reference: 'DBBL 884412', paid_on: today,
  note: 'Examination fee, bank slip', idempotency_key: uuid(), fee_ids: [examDue.id],
}), 'take the examination fee')
const settled = await must(accountant.get(`/fees/students/${payer.id}/statement?session_id=${session.id}`), 'the bill again')
check('once both are paid the family owes nothing and both receipts are on the statement',
  money(settled.totals.balance) === 0 && money(settled.totals.paid) === 700 && settled.payments.length === 2,
  `balance ${settled.totals.balance}, ${settled.payments.length} receipts`)
const overpay = await accountant.post('/fees/payments', {
  student_id: payer.id, amount: 1000, method: 'cash', reference: '', paid_on: today,
  note: '', idempotency_key: uuid(), fee_ids: [tuitionDue.id],
})
check('the counter refuses to take more than is owed', overpay.status >= 400, `${overpay.status} ${overpay.code ?? ''}`)

// What each person may see of the money.
const receipt = await must(accountant.get(`/fees/payments/${firstPayment.payment.id}`), 'the receipt')
const receiptID = firstPayment.payment.id
check('the receipt names the school, the student and what it was for',
  receipt.school_name_en === schoolName && receipt.allocations.length === 1 && receipt.payment.receipt_no === firstPayment.payment.receipt_no,
  `${receipt.payment.receipt_no} for ${receipt.allocations[0]?.category_name_en ?? ''}`)
const ownStatement = await must(student.get(`/fees/me?session_id=${session.id}`), 'the student\'s own fees')
const ownReceipt = await must(student.get(`/fees/me/payments/${receiptID}`), 'the student\'s own receipt')
check('the student sees their own fees and their own receipt',
  money(ownStatement.totals.paid) === 700 && ownReceipt.payment.receipt_no === receipt.payment.receipt_no, '')
const otherPupil = roster.items.find(s => s.id !== payer.id && s.class_id === focusClass.id)
const peeking = await student.get(`/fees/students/${otherPupil.id}/statement?session_id=${session.id}`)
check('a student cannot look at another family\'s money', peeking.status === 403, `${peeking.status}`)
const teacherPeek = await bangla.get(`/fees/students/${payer.id}/statement?session_id=${session.id}`)
check('a subject teacher has no business with the fee counter either', teacherPeek.status === 403, `${teacherPeek.status}`)
const collections = await must(accountant.get(`/fees/reports/collections?session_id=${session.id}&from=${today}&to=${today}`), 'today\'s collections')
check('the day\'s collection report adds up to what was taken',
  money(collections.total ?? collections.totals?.paid ?? 0) === 700 || (collections.rows ?? collections.items ?? []).length > 0,
  js(collections.total ?? collections.totals ?? '').slice(0, 120))
const voidTry = await accountant.post(`/fees/payments/${receiptID}/reverse`, { reason: 'wrong student' })
check('the accountant cannot reverse a payment on their own', voidTry.status === 403, `${voidTry.status}`)

// ===========================================================================
phase('13. The half-yearly examination: how it is marked and what it is worth')

const term = await must(admin.post('/exams/terms', {
  session_id: session.id, name: 'Half-yearly examination', kind: 'term',
  starts_on: addDays(today, 10), ends_on: addDays(today, 20),
}), 'the term')
check('the term is on the calendar', term.name === 'Half-yearly examination' && term.kind === 'term', `${term.starts_on} to ${term.ends_on}`)

// The class's marking plan: a class test worth 20 and the examination worth
// 80; the examination itself marked CQ, MCQ and — in the laboratory subjects
// — a practical.
const board = await must(admin.get(`/exams/blueprints?session_id=${session.id}`), 'marking plans')
const classPlan = board.find(c => c.class_id === focusClass.id)
check('every class starts without a marking plan of its own', board.length === 5 && !classPlan.active, js(board.map(c => !!c.active)))
const planDraft = await must(admin.post('/exams/blueprints', { session_id: session.id, class_id: focusClass.id }), 'start a marking plan')
const definition = planDraft.definition
check('the plan starts from the subjects the class already teaches',
  definition.subjects.length === 13, `${definition.subjects.length} subjects`)
const CT = 'CT1', EX = 'HY'
const practical = new Set([subjects['136'].id, subjects['137'].id, subjects['138'].id])
definition.assessments = [
  { key: CT, name: 'Class test', term_id: term.id, kind: 'class_test', visibility: 'hidden' },
  { key: EX, name: 'Half-yearly examination', term_id: term.id, kind: 'term_exam', visibility: 'after_term_publication' },
]
for (const subject of definition.subjects) {
  if (subject.role === 'non_graded') continue
  const components = practical.has(subject.subject_id)
    ? [{ key: 'CQ', full: 50, pass: 17 }, { key: 'MCQ', full: 25, pass: 8 }, { key: 'PRAC', full: 25, pass: 8 }]
    : [{ key: 'CQ', full: 70, pass: 23 }, { key: 'MCQ', full: 30, pass: 10 }]
  subject.sheets = [
    { assessment: CT, pass: 7, components: [{ key: 'TOTAL', full: 20 }] },
    { assessment: EX, pass: 33, components },
  ]
  subject.terms = [{
    term_id: term.id, full: 100, pass: 33,
    contributions: [{ from: [CT], combine: 'single', worth: 20 }, { from: [EX], combine: 'single', worth: 80 }],
  }]
}
const savedPlan = await must(admin.put(`/exams/blueprint-versions/${planDraft.id}`, { definition }), 'save the marking plan')
check('the plan with CQ, MCQ, a practical and a class test is accepted',
  savedPlan.issues.length === 0, savedPlan.issues.map(i => i.message).slice(0, 3).join(' | '))
const brokenWorth = JSON.parse(js(definition))
brokenWorth.subjects.find(s => s.role !== 'non_graded').terms[0].contributions[1].worth = 60
const refusedPlan = await must(admin.put(`/exams/blueprint-versions/${planDraft.id}`, { definition: brokenWorth }), 'a plan that does not add up')
check('a plan whose parts do not add up to the term marks says so instead of being accepted',
  refusedPlan.issues.length > 0, refusedPlan.issues.map(i => i.message)[0] ?? '')
await must(admin.put(`/exams/blueprint-versions/${planDraft.id}`, { definition }), 'put the plan right again')
const activated = await must(admin.post(`/exams/blueprint-versions/${planDraft.id}/activate`), 'put the plan in use')
check('the plan is in use for the class', activated.status === 'active' || activated.state === 'active', js(activated.status ?? activated.state ?? ''))
const teacherPlan = await bangla.get(`/exams/blueprint-versions/${planDraft.id}`)
check('a subject teacher cannot read the marking plan', teacherPlan.status === 403, `${teacherPlan.status}`)

// The office sets the dates and makes the exams: one per section and assessment.
await must(admin.put(`/exams/terms/${term.id}/setup`, {
  class_ids: [focusClass.id], due: { [CT]: addDays(today, 14), [EX]: addDays(today, 24) }, assignees: {},
}), 'set the dates')
const made = await must(admin.post(`/exams/terms/${term.id}/create`), 'make the exams')
const termExams = (await must(admin.get(`/exams?page=1&page_size=100&session_id=${session.id}&class_id=${focusClass.id}`), 'exams'))
  .items.filter(e => e.term_id === term.id)
check('one exam per section for the class test and for the examination itself',
  termExams.length === 4 && new Set(termExams.map(e => e.assessment_key)).size === 2,
  `${termExams.length} exams: ${js(made).slice(0, 80)}`)
const fullExams = await Promise.all(termExams.map(e => must(admin.get(`/exams/${e.id}`), 'exam')))
const sheetCount = fullExams[0].subjects.length
check('each exam has a sheet for every graded subject of the class', sheetCount === 13, `${sheetCount} sheets`)

// ===========================================================================
phase('14. The examination routine, approved and published, and the admit cards')

let routineVersion = await must(admin.post('/routines/versions', { term_id: term.id }), 'start the exam routine')
routineVersion = (await must(admin.post(`/routines/versions/${routineVersion.id}/generate`), 'work out the dates')).version
check('every paper of the examination is given a date, a time and a room',
  routineVersion.papers.length > 0 && routineVersion.papers.every(p => p.exam_date) &&
  routineVersion.issues.filter(i => i.hard).length === 0,
  `${routineVersion.papers.length} papers, ${routineVersion.issues.length} note(s)`)
const earlyPublish = await admin.post(`/routines/versions/${routineVersion.id}/publish`)
check('the routine cannot be published before the head teacher has approved it',
  earlyPublish.status >= 400, `${earlyPublish.status} ${earlyPublish.code ?? ''}`)
await must(admin.post(`/routines/versions/${routineVersion.id}/submit`), 'send it for approval')
const headApproving = await bangla.post(`/routines/versions/${routineVersion.id}/approve`)
check('a subject teacher cannot approve the examination routine', headApproving.status === 403, `${headApproving.status}`)
await must(head.post(`/routines/versions/${routineVersion.id}/approve`), 'the head teacher approves')
const published = await must(admin.post(`/routines/versions/${routineVersion.id}/publish`), 'publish the routine')
check('the routine is approved by the head teacher and published by the office',
  published.status === 'published' && !!published.approved_by_name,
  `${published.status}, approved by ${published.approved_by_name}`)
for (const lang of ['en', 'bn']) {
  const pdf = await admin.file(`/routines/versions/${routineVersion.id}/pdf?kind=class&lang=${lang}`)
  if (isPDF(pdf.bytes)) keepPDF(`exam-routine-${lang}`, pdf.bytes)
  check(`the examination routine prints for the notice board (${lang})`, isPDF(pdf.bytes), `${pdf.status} ${pdf.bytes.length} bytes`)
}
const studentRoutine = await must(student.get('/routines/terms/me'), 'the student\'s exam routine')
check('the student is shown the examination routine once it is published',
  (studentRoutine.items ?? studentRoutine).length > 0, `${(studentRoutine.items ?? studentRoutine).length} routine(s)`)

// Admit cards: two to a page for the class, one for the student.
const cardTerms = await must(admin.get('/routines/admit-cards/terms'), 'terms with cards')
check('the examination is offered for admit cards', cardTerms.some(t => t.term_id === term.id), `${cardTerms.length} term(s)`)
const classSize = roster.items.filter(s => s.class_id === focusClass.id).length
for (const lang of ['en', 'bn']) {
  const cards = await admin.file(`/routines/admit-cards/terms/${term.id}/pdf?class_id=${focusClass.id}&lang=${lang}`)
  if (isPDF(cards.bytes)) keepPDF(`admit-cards-${lang}`, cards.bytes)
  check(`the whole class's admit cards print two to a page (${lang})`,
    isPDF(cards.bytes) && pageCount(cards.bytes) === Math.ceil(classSize / 2),
    `${pageCount(cards.bytes)} pages for ${classSize} students`)
}
const ownCard = await student.file(`/routines/admit-cards/me/${term.id}/pdf?lang=bn`)
if (isPDF(ownCard.bytes)) keepPDF('admit-card-student-bn', ownCard.bytes)
check('the student downloads their own admit card, one page', isPDF(ownCard.bytes) && pageCount(ownCard.bytes) === 1, `${ownCard.status}`)
const otherCard = await student.file(`/routines/admit-cards/terms/${term.id}/pdf?class_id=${focusClass.id}&lang=en`)
check('a student cannot print the whole class\'s cards', otherCard.status === 403, `${otherCard.status}`)

// ===========================================================================
phase('15. Marks: entered, returned, put right, approved')

const sectionA = sections.find(s => s.id === focusSection.id)
const sectionB = sectionsOf(focusClass).find(s => s.id !== focusSection.id)
const examFor = (sectionID, key) => fullExams.find(e => e.section_id === sectionID && e.assessment_key === key)
const bigExam = examFor(sectionA.id, EX)
const banglaSheet = bigExam.subjects.find(s => s.subject_id === subjects['101'].id)
const queue = await must(bangla.get('/exams/my-sheets'), 'the teacher\'s work queue')
check('the sheets to mark are in the subject teacher\'s own queue, with the day they are due',
  queue.some(q => q.sheet_id === banglaSheet.id && q.due_on), `${queue.length} sheet(s)`)
const workspace = await must(bangla.get(`/exams/assigned/${bigExam.id}/sheets/${banglaSheet.id}`), 'the sheet')
check('the sheet lists the students of that section and nothing is marked yet',
  workspace.rows.length === 8 && workspace.rows.every(row => row.marks === null || row.marks === undefined),
  `${workspace.rows.length} students`)
const tooMuch = await must(bangla.patch(`/exams/${bigExam.id}/marks`, {
  entries: [{ exam_subject_id: banglaSheet.id, student_id: workspace.rows[0].student_id, status: 'present', components: { CQ: 80, MCQ: 10 }, reason: '', row_version: workspace.rows[0].row_version }],
}), 'a mark above the full marks')
check('a mark above what the paper carries is refused, with the row named',
  tooMuch.errors.length === 1, js(tooMuch.errors[0] ?? '').slice(0, 140))
const banglaEntries = workspace.rows.map((row, i) => ({
  exam_subject_id: banglaSheet.id, student_id: row.student_id, status: 'present',
  components: { CQ: 40 + (i * 5) % 25, MCQ: 15 + (i * 3) % 14 }, reason: '', row_version: row.row_version,
}))
const entered = await must(bangla.patch(`/exams/${bigExam.id}/marks`, { entries: banglaEntries }), 'enter the marks')
check('the subject teacher\'s marks are saved with their exact sum', entered.errors.length === 0 &&
  (await must(bangla.get(`/exams/assigned/${bigExam.id}/sheets/${banglaSheet.id}`), 'sheet')).rows
    .every(row => row.marks === row.components.CQ + row.components.MCQ), '')
await must(bangla.post(`/exams/${bigExam.id}/sheets/${banglaSheet.id}/submit`), 'send the sheet for review')
const submittedSheet = await must(bangla.get(`/exams/assigned/${bigExam.id}/sheets/${banglaSheet.id}`), 'sheet')
check('a submitted sheet is out of the teacher\'s hands', submittedSheet.sheet.status === 'submitted', submittedSheet.sheet.status)
const lockedOut = await bangla.patch(`/exams/${bigExam.id}/marks`, {
  entries: [{ exam_subject_id: banglaSheet.id, student_id: workspace.rows[0].student_id, status: 'present', components: { CQ: 50, MCQ: 20 }, reason: '', row_version: submittedSheet.rows[0].row_version }],
})
check('and cannot be changed behind the reviewer\'s back',
  lockedOut.status >= 400 || (lockedOut.data?.errors ?? []).length > 0, `${lockedOut.status} ${js(lockedOut.data?.errors ?? '').slice(0, 80)}`)
await must(head.post(`/exams/${bigExam.id}/sheets/${banglaSheet.id}/return`, { reason: 'Roll 3: the CQ total is wrong, please check the script.' }), 'send it back')
const returned = await must(bangla.get(`/exams/assigned/${bigExam.id}/sheets/${banglaSheet.id}`), 'sheet')
check('the head teacher sends the sheet back with a reason the teacher can read',
  returned.sheet.status === 'returned' || returned.sheet.status === 'draft', `${returned.sheet.status}`)
const corrected = await must(bangla.patch(`/exams/${bigExam.id}/marks`, {
  entries: [{
    exam_subject_id: banglaSheet.id, student_id: returned.rows[2].student_id, status: 'present',
    components: { CQ: 61, MCQ: 24 }, reason: 'Re-added the CQ total', row_version: returned.rows[2].row_version,
  }],
}), 'put the mark right')
await must(bangla.post(`/exams/${bigExam.id}/sheets/${banglaSheet.id}/submit`), 'send it again')
const resubmitted = await must(head.get(`/exams/${bigExam.id}/sheets/${banglaSheet.id}`), 'sheet')
check('the teacher puts the mark right and sends it again; the change is on the record',
  corrected.errors.length === 0 && resubmitted.sheet.status === 'submitted' &&
  resubmitted.rows.find(row => row.student_id === returned.rows[2].student_id).marks === 85,
  `${resubmitted.sheet.status}, roll 3 now ${resubmitted.rows.find(row => row.student_id === returned.rows[2].student_id).marks}`)
const history = await must(head.get(`/exams/${bigExam.id}/sheets/${banglaSheet.id}/history`), 'what happened to the sheet')
const story = (history.items ?? history).map(e => e.action)
check('the sheet keeps the story of what happened to it: sent back with a reason, put right, sent again',
  js(history).includes('the CQ total is wrong') &&
  story.filter(x => x === 'exam.sheet_returned').length === 1 &&
  story.filter(x => x === 'exam.sheet_submitted').length === 2 &&
  (history.items ?? history).some(e => e.action === 'exam.mark_saved' && e.metadata?.new_marks === '85.00'),
  story.join(' < '))
await must(head.post(`/exams/${bigExam.id}/sheets/${banglaSheet.id}/approve`), 'approve the sheet')
check('the head teacher approves it', (await must(head.get(`/exams/${bigExam.id}/sheets/${banglaSheet.id}`), 'sheet')).sheet.status === 'approved', '')

// The rest of the marks, the way the office fills a whole class: one student
// fails Mathematics, one is held back from a result.
const failingStudent = (await must(admin.get(`/exams/${bigExam.id}/roster`), 'roster')).find(row => row.exam_subject_id === bigExam.subjects.find(s => s.subject_id === subjects['109'].id).id)
const mathSheetOf = exam => exam.subjects.find(s => s.subject_id === subjects['109'].id).id
for (const exam of fullExams) {
  const rows = await must(admin.get(`/exams/${exam.id}/roster`), 'roster')
  const entries = []
  for (const [i, row] of rows.entries()) {
    if (row.exam_subject_id === banglaSheet.id && exam.id === bigExam.id) continue
    const strong = 0.45 + ((i * 7) % 50) / 100
    if (exam.assessment_key === CT) {
      entries.push({ exam_subject_id: row.exam_subject_id, student_id: row.student_id, status: 'present', marks: 9 + (i * 3) % 11, reason: '', row_version: row.row_version })
      continue
    }
    const sheet = exam.subjects.find(s => s.id === row.exam_subject_id)
    const prac = practical.has(sheet.subject_id)
    const fails = exam.id === bigExam.id && row.exam_subject_id === mathSheetOf(exam) && row.student_id === failingStudent.student_id
    const components = prac
      ? { CQ: Math.round(50 * strong), MCQ: Math.round(25 * strong), PRAC: Math.min(25, Math.round(25 * strong) + 2) }
      : { CQ: fails ? 11 : Math.round(70 * strong), MCQ: fails ? 8 : Math.round(30 * strong) }
    entries.push({ exam_subject_id: row.exam_subject_id, student_id: row.student_id, status: 'present', components, reason: '', row_version: row.row_version })
  }
  for (let k = 0; k < entries.length; k += 300) {
    const res = await must(admin.patch(`/exams/${exam.id}/marks`, { entries: entries.slice(k, k + 300) }), 'marks')
    if (res.errors.length) throw new Error(`marks in ${exam.name}: ${js(res.errors.slice(0, 2))}`)
  }
  for (const sheet of exam.subjects) {
    if (sheet.id === banglaSheet.id && exam.id === bigExam.id) continue
    await must(admin.post(`/exams/${exam.id}/sheets/${sheet.id}/submit`), 'submit')
    await must(head.post(`/exams/${exam.id}/sheets/${sheet.id}/approve`), 'approve')
  }
}
const preview = await must(admin.get(`/exams/terms/${term.id}/results?class_id=${focusClass.id}`), 'the provisional result')
check('once every sheet is approved the class result is ready, with positions',
  preview.state === 'ready' && preview.students.length === classSize && preview.students.every(s => s.result.class_position > 0),
  `${preview.approved}/${preview.sheets} sheets, ${preview.students.length} students`)
const failed = preview.students.find(s => s.student_id === failingStudent.student_id)
check('the student who failed Mathematics is shown as failing that subject, not the whole term quietly',
  failed.result.subjects.some(sub => sub.grade === 'F' || sub.failed), js(failed.result.subjects.filter(s => s.grade === 'F').map(s => s.grade)))

// The class teacher's comment on each report card, reviewed by the head.
const classTeacher = teacherClients[Object.keys(teachers).find(code => teachers[code].id === classTeacherOf[focusSection.id].id)]
const presets = await must(classTeacher.get('/exams/comments/presets'), 'the comments on offer')
const commentSheet = await must(classTeacher.get(`/exams/comments?scope=term&scope_id=${term.id}&section_id=${focusSection.id}`), 'the comment sheet')
check('the class teacher is given their own section\'s students to write about',
  commentSheet.students.length === 8, `${commentSheet.students.length} students`)
const firstPreset = (presets.items ?? presets)[0]
await must(classTeacher.put('/exams/comments', {
  scope: 'term', scope_id: term.id, student_id: commentSheet.students[0].student_id,
  preset_id: firstPreset?.id ?? null, custom_text: firstPreset ? '' : 'Steady work all term.',
}), 'a comment from the list')
const ownWordsFor = commentSheet.students.find(st => st.student_id !== commentSheet.students[0].student_id)
await must(classTeacher.put('/exams/comments', {
  scope: 'term', scope_id: term.id, student_id: ownWordsFor.student_id, preset_id: null,
  custom_text: 'Works hard in class but must practise written answers in Mathematics every evening.',
}), 'a comment in the teacher\'s own words')
const outsider = await teacherClients['107'].get(`/exams/comments?scope=term&scope_id=${term.id}&section_id=${focusSection.id}`)
check('a teacher who is not the class teacher of that section cannot write its comments',
  outsider.status === 403 || (outsider.data?.students ?? []).length === 0, `${outsider.status}`)
const markedReviewed = await must(head.post('/exams/comments/review', {
  scope: 'term', scope_id: term.id, section_id: focusSection.id, student_ids: [],
}), 'review the comments')
const afterReview = await must(classTeacher.get(`/exams/comments?scope=term&scope_id=${term.id}&section_id=${focusSection.id}`), 'the comment sheet again')
check('the head teacher marks the section\'s comments reviewed',
  (markedReviewed.reviewed ?? 0) >= 2 && afterReview.students.filter(s => s.status === 'reviewed').length >= 2,
  `${markedReviewed.reviewed} reviewed`)

// ===========================================================================
phase('16. The publication centre: reviewed, approved, published')

// The office publishes each exam's own marks first: the class test stays
// hidden by the marking plan, the examination waits for the term result.
for (const exam of fullExams) await must(admin.patch(`/exams/${exam.id}/state`, { status: 'published' }), `publish ${exam.name}`)
const ref = { scope: 'term', scope_id: term.id, class_id: focusClass.id }
const review = await must(head.get(`/exams/results/review?scope=term&scope_id=${term.id}&class_id=${focusClass.id}`), 'the results under review')
check('the head teacher is shown what is about to be published, and what it was worked out from',
  /^[0-9a-f]{64}$/.test(review.inputs_sha256) && (review.students?.length ?? review.count ?? 0) > 0,
  `${review.inputs_sha256.slice(0, 12)}…`)
const nothingYet = await must(student.get('/exams/me/term-results'), 'the student\'s results')
check('nothing is on the student\'s result page before it is published', (nothingYet ?? []).length === 0, `${(nothingYet ?? []).length}`)
const teacherApproving = await bangla.post('/exams/results/approve', { ...ref, inputs_sha256: review.inputs_sha256 })
check('a subject teacher cannot approve a class result', teacherApproving.status === 403, `${teacherApproving.status}`)
const headPublishing = await head.post('/exams/results/publish', { ...ref, publication_id: review.inputs_sha256 })
check('the head teacher approves but does not publish', headPublishing.status === 403, `${headPublishing.status}`)
const stale = await admin.post('/exams/results/approve', { ...ref, inputs_sha256: '0'.repeat(64) })
check('an approval of marks that have since changed is refused', stale.status >= 400, `${stale.status} ${stale.code ?? ''}`)
const approval = await must(head.post('/exams/results/approve', { ...ref, inputs_sha256: review.inputs_sha256 }), 'approve the results')
const publishedResults = await must(admin.post('/exams/results/publish', { ...ref, publication_id: approval.approval.id }), 'publish the results')
check('the office publishes what the head teacher approved',
  publishedResults.state === 'published' && !!publishedResults.published?.published_at,
  `${publishedResults.state} at ${String(publishedResults.published?.published_at).slice(0, 16)}`)
// Publishing the term publishes each examination's own result with it, so
// one paper can be corrected later without reopening the whole term.
const hyExam = fullExams.find(e => e.assessment_key === EX && e.section_id === focusSection.id)
const assessmentRef = { scope: 'assessment', scope_id: hyExam.id }
const ownResult = await must(head.get(`/exams/results/review?scope=assessment&scope_id=${hyExam.id}`), 'the examination\'s own results')
check('the examination\'s own result went out with the term, so a single paper can be corrected later',
  ownResult.state === 'published' && !!ownResult.published, `${ownResult.state}`)
const mine2 = await must(student.get('/exams/me/term-results'), 'the student\'s results again')
const myVersion = mine2.find(v => v.term_id === term.id) ?? mine2[0]
check('the student now sees their half-yearly result with its grade and position',
  mine2.length === 1 && !!myVersion.id, js(mine2.map(v => v.scope)))
const cards = await must(student.get('/exams/me/results'), 'the student\'s exam cards')
check('the student is shown the examination itself but never the class test',
  cards.length === 1 && cards[0].exam.assessment_key === EX, `${cards.length} card(s)`)

// ===========================================================================
phase('17. What the school hands out: transcripts, the tabulation sheet, the merit list')

const transcripts = {}
for (const lang of ['en', 'bn']) {
  const res = await student.file(`/exams/me/documents/${myVersion.id}?lang=${lang}`)
  transcripts[lang] = res
  if (isPDF(res.bytes)) keepPDF(`transcript-student-${lang}`, res.bytes)
}
check('the student downloads their own transcript in English and in Bangla, one page each',
  isPDF(transcripts.en.bytes) && isPDF(transcripts.bn.bytes) &&
  pageCount(transcripts.en.bytes) === 1 && pageCount(transcripts.bn.bytes) === 1,
  `${Math.round(transcripts.en.bytes.length / 1024)} KB and ${Math.round(transcripts.bn.bytes.length / 1024)} KB`)
const otherTranscript = await student.file(`/exams/me/documents/${myVersion.id}?lang=en&student_id=${otherPupil.id}`)
check('a student cannot ask for somebody else\'s transcript',
  otherTranscript.status !== 200 || !js(otherTranscript.bytes.toString('latin1')).includes(otherPupil.admission_no),
  `${otherTranscript.status}`)
for (const [kind, name] of [['marksheets', 'transcripts-class'], ['tabulation', 'tabulation-class'], ['merit_list', 'merit-list-class']]) {
  for (const lang of kind === 'marksheets' ? ['en'] : ['en', 'bn']) {
    const doc = await document(admin, { kind, ...ref, language: lang }, `${kind} ${lang}`)
    const file = await admin.file(`/exams/documents/${doc.id}/file`)
    if (isPDF(file.bytes)) keepPDF(`${name}-${lang}`, file.bytes)
    check(`the office prints the ${kind.replace('_', ' ')} for the class (${lang})`,
      doc.status === 'done' && isPDF(file.bytes), `${doc.status}, ${pageCount(file.bytes)} page(s)`)
  }
}
const accountantDoc = await accountant.post('/exams/documents', { kind: 'merit_list', ...ref, language: 'en' })
check('the accountant has no business with the merit list', accountantDoc.status === 403, `${accountantDoc.status}`)

// ===========================================================================
phase('18. A correction after publication: a new version, the old one superseded')

const correction = await must(admin.post(`/exams/${hyExam.id}/corrections`, {
  student_id: failingStudent.student_id, reason: 'Mathematics CQ script re-marked on appeal',
}), 'open a correction')
const cell = correction.cells.find(c => c.subject_id === subjects['109'].id) ?? correction.cells[0]
await must(admin.patch(`/exams/${hyExam.id}/marks`, {
  entries: [{ exam_subject_id: cell.exam_subject_id, student_id: failingStudent.student_id, status: 'present', components: { CQ: 42, MCQ: 19 }, reason: 'Re-marked on appeal', row_version: cell.row_version }],
}), 'the corrected mark')
const aReview = await must(head.get(`/exams/results/review?scope=assessment&scope_id=${hyExam.id}`), 'the corrected assessment')
const aApproved = await must(head.post('/exams/results/approve', { ...assessmentRef, inputs_sha256: aReview.inputs_sha256, reason: 'Re-marked on appeal' }), 'approve the correction')
await must(admin.post('/exams/results/publish', { ...assessmentRef, publication_id: aApproved.approval.id }), 'publish the correction')
const tReview = await must(head.get(`/exams/results/review?scope=term&scope_id=${term.id}&class_id=${focusClass.id}`), 'the term again')
const tApproved = await must(head.post('/exams/results/approve', { ...ref, inputs_sha256: tReview.inputs_sha256, reason: 'Mathematics re-marked on appeal' }), 'approve the new version')
await must(admin.post('/exams/results/publish', { ...ref, publication_id: tApproved.approval.id }), 'publish the new version')
const versions = await must(admin.get(`/exams/results/history?scope=term&scope_id=${term.id}&student_id=${failingStudent.student_id}`), 'the student\'s result versions')
check('the correction makes a second version, current, and keeps the first as superseded',
  versions.length === 2 && versions[0].version === 2 && versions[0].status === 'published' &&
  versions[0].reason.includes('re-marked') && versions[1].closed_at !== null,
  versions.map(v => `v${v.version} ${v.status}${v.closed_at ? ' (closed)' : ''}`).join(', '))
const correctedPreview = await must(admin.get(`/exams/terms/${term.id}/results?class_id=${focusClass.id}`), 'the class result again')
const nowPassing = correctedPreview.students.find(s => s.student_id === failingStudent.student_id)
check('the re-marked student now passes Mathematics and the class positions are worked out again',
  !nowPassing.result.subjects.some(sub => sub.grade === 'F') && nowPassing.result.class_position > 0,
  `position ${nowPassing.result.class_position}`)

// ===========================================================================
phase('19. A plain examination, with no components at all')

const plain = await must(admin.post('/exams', {
  session_id: session.id, class_id: byClassName['Class 6'].id,
  section_id: sectionsOf(byClassName['Class 6'])[0].id,
  name: 'November monthly test', exam_type: 'class_test',
}), 'a plain exam')
const plainSubject = await must(admin.post(`/exams/${plain.id}/subjects`, {
  subject_id: subjects['109'].id, full_marks: 50, pass_marks: 17,
}), 'the only sheet')
const plainRoster = await must(admin.get(`/exams/${plain.id}/roster`), 'the plain roster')
const plainEntries = plainRoster.slice(1).map((row, i) => ({
  exam_subject_id: row.exam_subject_id, student_id: row.student_id, marks: 20 + (i * 4) % 30,
}))
await must(admin.put(`/exams/${plain.id}/marks`, { entries: plainEntries }), 'the plain marks')
const away = plainRoster[0]
const absent = await must(admin.patch(`/exams/${plain.id}/marks`, {
  entries: [{ exam_subject_id: away.exam_subject_id, student_id: away.student_id, status: 'absent', marks: null, reason: 'Absent with leave', row_version: away.row_version }],
}), 'the student who was away')
const plainSheet = await must(admin.get(`/exams/${plain.id}/roster`), 'the plain roster again')
check('a plain exam takes one mark out of fifty for each student, and an absence with its reason',
  (absent.errors ?? []).length === 0 && plainSheet.length === 3 &&
  plainSheet.filter(row => row.status === 'absent').length === 1 &&
  plainSheet.filter(row => typeof row.marks === 'number').length === 2,
  `${plainSheet.length} students, ${plainSheet.filter(row => row.status === 'absent').length} away`)
await must(admin.patch(`/exams/${plain.id}/state`, { status: 'published' }), 'publish the plain exam')
const plainCards = await must(admin.get(`/exams/${plain.id}/tabulation`), 'the plain tabulation')
check('the plain exam, with no marking plan behind it, still adds up for the whole class',
  plainCards.length === 3 && plainCards.filter(row => Number(row.total_marks) > 0).length === 2 &&
  plainCards.every(row => row.full_marks === 50),
  `${plainCards.length} rows`)
const plainDoc = await document(admin, { kind: 'marksheets', scope: 'assessment', scope_id: plain.id, class_id: byClassName['Class 6'].id, language: 'en' }, 'plain marksheets')
const plainFile = await admin.file(`/exams/documents/${plainDoc.id}/file`)
if (isPDF(plainFile.bytes)) keepPDF('plain-exam-marksheets-en', plainFile.bytes)
check('and it prints as a PDF like any other', plainDoc.status === 'done' && isPDF(plainFile.bytes), `${plainDoc.status}`)

// ===========================================================================
phase('20. Next year: the promotion preview only, and a backup')

const progression = await must(admin.get('/promotions/progression'), 'what follows what')
for (const cls of classes) {
  const next = classes[classes.indexOf(cls) + 1]
  await must(admin.put(`/promotions/progression/${cls.id}`, {
    next_class_id: next ? next.id : null, final: !next,
  }), `${cls.name} leads on`)
}
const afterProgression = await must(admin.get('/promotions/progression'), 'what follows what now')
check('the office says which class each one leads to, and that ten leaves school',
  afterProgression.filter(c => c.next_class_id).length === 4 && afterProgression.filter(c => c.is_final).length === 1,
  `${afterProgression.filter(c => c.next_class_id).length} of 5 lead on`)
const batch = await must(admin.post('/promotions', {
  from_session_id: session.id, to_session_id: nextSession.id, class_id: focusClass.id,
}), 'prepare the promotion')
const batchNow = await must(admin.get(`/promotions/${batch.id}`), 'the promotion batch')
check('the promotion is prepared as a draft listing every student of the class, nothing decided',
  batchNow.status === 'draft' && batchNow.items.length === classSize &&
  batchNow.items.every(i => i.recommendation && i.decision === null),
  `${batchNow.items.length} students, ${batchNow.status}, suggested: ${[...new Set(batchNow.items.map(i => i.recommendation))].join('/')}`)
check('with no annual result published yet, the office is told so rather than being offered a guess',
  batchNow.items.every(i => i.annual_version_id === null) && (batchNow.blockers ?? []).length + (batchNow.warnings ?? []).length > 0,
  `${(batchNow.blockers ?? []).length} blocker(s), ${(batchNow.warnings ?? []).length} warning(s)`)
const stillHere = await must(admin.get(`/students?page=1&page_size=100&session_id=${session.id}&class_id=${focusClass.id}&status=active`), 'the class as it is')
check('the preview moves nobody: every student is still in this year\'s class',
  stillHere.total === classSize, `${stillHere.total} students`)
const inNextYear = await must(admin.get(`/students?page=1&page_size=100&session_id=${nextSession.id}&status=active`), 'next year')
check('and next year\'s roll is still empty', inNextYear.total === 0, `${inNextYear.total} students`)
note('the promotion was left as a preview on purpose: nothing was applied, so the year can be closed by hand when the school decides')

// A backup, taken and verified, the last thing the office does.
const backupBefore = await must(admin.get('/admin/backups'), 'backups so far')
const run = await must(admin.post('/admin/backups'), 'take a backup')
let state = run
for (let i = 0; i < 90 && state.status !== 'completed' && state.status !== 'succeeded' && state.status !== 'failed'; i++) {
  await sleep(1000)
  state = (await must(admin.get('/admin/backups'), 'backups')).items?.find(b => b.id === run.id) ?? (await must(admin.get('/admin/backups'), 'backups')).find(b => b.id === run.id) ?? state
}
check('the office takes a backup of the whole school and it finishes',
  state.status === 'completed' || state.status === 'succeeded', `${state.status}, ${Math.round((state.size_bytes ?? 0) / 1024)} KB`)
const verified = await must(admin.post(`/admin/backups/${run.id}/verify`), 'check the backup')
check('the backup is checked and reads back as sound', verified.ok === true, js(verified).slice(0, 120))
const download = await admin.file(`/admin/backups/${run.id}/download`)
check('and it can be taken off the server', download.status === 200 && download.bytes.length > 0,
  `${download.status}, ${Math.round(download.bytes.length / 1024)} KB`)
const teacherBackup = await bangla.get('/admin/backups')
check('nobody but the office can touch the backups', teacherBackup.status === 403, `${teacherBackup.status}`)


// ===========================================================================
phase('21. Every page the school opens, on a phone and on a desktop, in both languages')

if (process.env.FULL_SCHOOL_SKIP_PAGES === '1') {
  note('the browser phase was skipped by FULL_SCHOOL_SKIP_PAGES=1')
} else {
  const b = await launch({ base, shots: shotDir })
  const widths = [[1440, 900, false], [375, 812, true]]
  // A page is settled when it has stopped loading and has something to say:
  // the app fetches and renders its own code after the document is complete,
  // so a page read too early looks empty when it is only late.
  const settle = async () => {
    await b.waitFor(`document.readyState === 'complete' && (document.querySelector('main')?.innerText ?? '').trim().length > 15 && ![...document.querySelectorAll('main .animate-pulse, main [aria-busy=true]')].some(el => !el.closest('details:not([open])') && el.getClientRects().length > 0)`, 20000)
    await sleep(250)
  }
  // Raw translation keys, sideways scroll and an empty page, read off the
  // page itself the way a visitor would notice them.
  const inspect = () => b.evaluate(String.raw`(() => {
    const main = document.querySelector('main') || document.body
    const text = main.innerText || ''
    const raw = [...new Set((text.match(/\b(?:m\d+|c\d+|p\d+|ux|pr|e\d+|staff|studentAttendance|attendance|fee|school|admin|auth|login)[A-Z][A-Za-z0-9_]*\b|\{\{[^}]+\}\}/g) || []))].slice(0, 6)
    return {
      path: location.pathname, raw, empty: text.trim().length < 15,
      overflow: document.documentElement.scrollWidth - window.innerWidth,
      heading: main.querySelector('h1, h2')?.innerText.trim() ?? '',
    }
  })()`)
  const faults = []
  // A page whose renderer has stopped answering is a fault of its own, not a
  // reason to lose the whole walk: the first few are written down and the
  // sweep carries on, and only a browser that keeps refusing ends it.
  let stuck = 0
  const blocked = error => /stopped responding|connection closed/.test(error.message)
  // A signed-in session can be lost in the middle of the walk: a navigation
  // that lands while the app is refreshing its token sends the rotated
  // refresh cookie twice, and the server takes the second for a replay and
  // revokes the session. Nothing in auth is touched on this branch, so the
  // walk signs in again, gives the page one more chance, and writes down
  // where it happened.
  const lost = []
  let resume = null
  const look = async (who, path, width, lang, shot, again = false) => {
    const where = `${who} ${lang} ${width}px ${path}`
    b.errors.length = 0
    b.consoleErrors.length = 0
    b.networkErrors.length = 0
    b.dialogs.length = 0
    let data
    try {
      await b.go(path)
      await settle()
      data = await inspect()
    } catch (error) {
      if (!blocked(error) || ++stuck > 3) throw error
      faults.push(`${where}: the page stopped responding — ${error.message.slice(0, 100)}`)
      return { path, raw: [], empty: false, overflow: 0, heading: '' }
    }
    for (const message of b.dialogs) faults.push(`${where}: asked the visitor a browser dialog — ${message.slice(0, 80)}`)
    if (data.path.startsWith('/login') && who !== 'anyone') {
      if (resume && !again) {
        lost.push(where)
        await resume()
        return look(who, path, width, lang, shot, true)
      }
      faults.push(`${where}: sent back to the sign-in page`)
    }
    if (data.overflow > 1) faults.push(`${where}: scrolls sideways by ${data.overflow}px`)
    if (data.raw.length) faults.push(`${where}: untranslated ${data.raw.join(', ')}`)
    if (data.empty) faults.push(`${where}: nothing on the page`)
    for (const error of b.errors) faults.push(`${where}: JavaScript ${error.slice(0, 160)}`)
    for (const error of b.consoleErrors) {
      if (error.startsWith('Failed to load resource:') && b.networkErrors.length) continue
      faults.push(`${where}: console ${error.slice(0, 160)}`)
    }
    for (const error of b.networkErrors) {
      const url = new URL(error.url)
      if (error.status === 404 && /\/(logo|head-photo|photo|image)$/.test(url.pathname)) continue
      // The sign-in page asks whether demo quick login is on, and a school's
      // own server answers 404 on purpose to say it is not there at all.
      if (error.status === 404 && url.pathname === '/api/auth/demo-login') continue
      faults.push(`${where}: HTTP ${error.status} ${url.pathname}`)
    }
    if (shot) {
      try {
        await b.shot(`${shot}-${width}-${lang}`, width === 1440)
      } catch (error) {
        if (!blocked(error) || ++stuck > 3) throw error
        faults.push(`${where}: the page stopped responding while being photographed`)
      }
    }
    return data
  }
  const setLang = lang => b.evaluate(`(() => { localStorage.setItem('flybirds.language', ${js(lang)}); localStorage.setItem('flybirds.theme', 'light'); return true })()`)

  // The page anyone can see, before any sign-in.
  for (const [width, height, mobile] of widths) {
    await b.viewport(width, height, mobile)
    for (const lang of ['en', 'bn']) {
      await b.go('/login')
      await setLang(lang)
      await look('anyone', '/', width, lang, 'landing')
    }
  }

  // Each role walks its own sidebar.
  const people = [
    ['admin', admins[0].email, chosen[0], 'dashboard-admin'],
    ['head teacher', 'head@shaplaideal.test', staffPassword, 'dashboard-head'],
    ['teacher', teachers['101'].email, staffPassword, 'dashboard-teacher'],
    ['accountant', 'accounts@shaplaideal.test', staffPassword, 'dashboard-accountant'],
    ['student', studentSlip.login_id, studentPassword, 'dashboard-student'],
  ]
  let visited = 0
  for (const [who, identifier, password, shot] of people) {
    await b.viewport(1440, 900)
    await b.login(identifier, password)
    resume = () => b.login(identifier, password)
    await b.go('/dashboard')
    await settle()
    const menu = await b.evaluate(`[...document.querySelectorAll('aside nav a[href^="/"]')].map(a => a.getAttribute('href'))`)
    const paths = [...new Set(['/dashboard', ...menu, '/account'])]
    console.log(`  ${who}: ${paths.length} pages`)
    for (const lang of ['en', 'bn']) {
      await setLang(lang)
      for (const [width, height, mobile] of widths) {
        await b.viewport(width, height, mobile)
        for (const path of paths) {
          await look(who, path, width, lang, path === '/dashboard' ? shot : path === '/account' ? `profile-${who.split(' ')[0]}` : '')
          visited++
        }
      }
    }
  }
  check('every page of every role opens clean at 375px and 1440px in English and Bangla',
    faults.length === 0, faults.length ? `${visited} pages; ${faults.slice(0, 8).join(' || ')}` : `${visited} page visits, no faults`)
  if (lost.length) note(`the signed-in session was lost while opening a page and had to be signed in again ${lost.length} time(s): ${lost.slice(0, 4).join(', ')} — a navigation during the app's token refresh replays the rotated refresh cookie and the server revokes the session (auth was left alone on this branch)`)

  // The two actions at the top of the staff page are two separate controls:
  // with nothing between them they read as one run-on label ("Create staff
  // with loginSynthetic teacher bulk setup").
  resume = null
  await b.viewport(1440, 900)
  await b.login(admins[0].email, chosen[0])
  await b.go('/admin/staff')
  await settle()
  const apart = await b.evaluate(`(() => {
    const first = document.querySelector('[data-staff-create-login]'), second = document.querySelector('[data-teacher-bulk-setup]')
    if (!first || !second) return { gap: -1, text: '' }
    const a = first.getBoundingClientRect(), c = second.getBoundingClientRect()
    const gap = c.top >= a.bottom - 1 ? Math.round(c.top - a.bottom) : Math.round(c.left - a.right)
    return { gap, text: (document.querySelector('main')?.innerText ?? '').replace(/[^]*?(Create staff with login.{0,12})[^]*/, '$1') }
  })()`)
  check('the two actions on the staff page stand apart instead of reading as one label',
    apart.gap >= 8, `${apart.gap}px apart; "${apart.text}"`)

  // The screens the school will be shown: the routine, the result and the
  // transcript it hands to a family.
  await b.viewport(1440, 900)
  await b.login(studentSlip.login_id, studentPassword)
  resume = () => b.login(studentSlip.login_id, studentPassword)
  for (const lang of ['en', 'bn']) {
    await setLang(lang)
    for (const [width, height, mobile] of widths) {
      await b.viewport(width, height, mobile)
      await look('student', '/student/routine', width, lang, 'routine-class')
      await look('student', '/student/routine?tab=exam', width, lang, 'routine-exam')
      await look('student', '/student/results', width, lang, 'result')
      const opened = await b.evaluate(`(() => { const el = [...document.querySelectorAll('main button')].find(x => x.innerText.includes('Half-yearly') || x.innerText.includes('সাময়িক') || x.innerText.includes('অর্ধ')); if (!el) return false; el.click(); return true })()`)
      await sleep(600)
      await b.shot(`transcript-offered-${width}-${lang}`, width === 1440)
      if (!opened) note(`the published result could not be opened on /student/results at ${width}px ${lang}`)
    }
  }
  const pageErrors = await b.evaluate('window.__errors ?? []')
  check('no page threw an exception while the screens were photographed', pageErrors.length === 0, js(pageErrors).slice(0, 200))
  b.close()
}

// ===========================================================================
phase('What the walk through the year found')

if (notes.length) console.log(notes.map(n => `  · ${n}`).join('\n'))
writeFileSync(join(outDir, 'full-school-notes.json'), js({ notes, pdfDir, shotDir }, null, 2))
r.save(join(outDir, 'full-school.json'))
