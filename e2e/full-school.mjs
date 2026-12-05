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
  const signIn = async () => {
    const res = await fetch(`${base}/api/auth/login`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: js({ identifier, email: identifier, password }),
    })
    if (res.status !== 200) throw new Error(`sign-in ${label}: HTTP ${res.status} ${(await res.text()).slice(0, 200)}`)
    token = (await res.json()).data.access_token
    signedInAt = Date.now()
    signIns++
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
