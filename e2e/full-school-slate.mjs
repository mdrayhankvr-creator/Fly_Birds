// Puts a disposable stack back to a clean slate: an empty school with the
// migration defaults (settings, grading, modules, permissions) and exactly
// two administrators who must choose their own passwords at the first
// sign-in. That is the state a school is handed over in, and the state
// full-school.mjs walks a whole year from.
//
// This is the automated stand-in for the owner's reset-school-data run. That
// command is deliberately hard to automate — it wants a verified archive, an
// interactive terminal and the school's name typed out — because it deletes a
// real school's records. Here nothing is worth protecting, so the database is
// simply recreated and the migrations build the defaults again.
//
// NEVER point this at a school's stack. It destroys every record.
//
//   node e2e/full-school-slate.mjs --project fbqa-cp1b --env-file <qa.env> --build
import { spawn } from 'node:child_process'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const repo = resolve(here, '..')
const args = process.argv.slice(2)
const flag = (name, fallback) => {
  const at = args.indexOf(`--${name}`)
  return at >= 0 && args[at + 1] ? args[at + 1] : fallback
}
const project = flag('project', process.env.FULL_SCHOOL_PROJECT || 'fbqa-cp1b')
const envFile = flag('env-file', process.env.FULL_SCHOOL_ENV_FILE ||
  join('C:', 'Users', 'Laptop Click', 'Fly_Birds_QA_env', project, 'qa.env'))
const compose = flag('compose', join(repo, 'deploy', 'compose.prod.yaml'))
const build = args.includes('--build')
const baseURL = process.env.E2E_BASE_URL || 'http://127.0.0.1:8092'
// The two administrators a handover creates. Names and addresses are the
// school's own, not a person's.
export const admins = [
  { name: 'Head Office Administrator', email: 'office.one@fullschool.test' },
  { name: 'Second Administrator', email: 'office.two@fullschool.test' },
]

const run = (command, commandArgs, options = {}) => new Promise((resolvePromise, reject) => {
  const child = spawn(command, commandArgs, { stdio: ['ignore', 'pipe', 'pipe'], ...options })
  let out = '', err = ''
  child.stdout.on('data', d => { out += d })
  child.stderr.on('data', d => { err += d })
  child.once('error', reject)
  child.once('close', code => code === 0
    ? resolvePromise({ out, err })
    : reject(new Error(`${command} ${commandArgs.join(' ')} exited ${code}\n${err.trim() || out.trim()}`)))
})
const dc = (...rest) => run('docker', ['compose', '-p', project, '--env-file', envFile, '-f', compose, ...rest])
const step = async (what, work) => {
  process.stdout.write(`slate: ${what} … `)
  const started = Date.now()
  const value = await work()
  console.log(`${((Date.now() - started) / 1000).toFixed(1)}s`)
  return value
}
const envValue = async name => {
  const { out } = await dc('config', '--format', 'json')
  const config = JSON.parse(out)
  return config.services?.backend?.environment?.[name] ?? ''
}

// Reads one variable out of the stack's own environment file, so the script
// never needs the password repeated on its command line.
async function postgres() {
  const url = await envValue('DATABASE_URL')
  const parsed = new URL(url)
  return { user: decodeURIComponent(parsed.username), database: parsed.pathname.slice(1) }
}

async function waitForHealth(timeoutMs = 180000) {
  const deadline = Date.now() + timeoutMs
  let last = ''
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`${baseURL}/api/healthz`, { signal: AbortSignal.timeout(4000) })
      if (res.ok) return
      last = `HTTP ${res.status}`
    } catch (error) { last = error.message }
    await new Promise(r => setTimeout(r, 1000))
  }
  throw new Error(`the stack did not become healthy within ${timeoutMs} ms (${last})`)
}

export async function cleanSlate() {
  const adminPassword = process.env.FULL_SCHOOL_ADMIN_PASSWORD
  if (!adminPassword) {
    throw new Error('set FULL_SCHOOL_ADMIN_PASSWORD (12–72 bytes): the clean slate gives both administrators this password to change')
  }
  const { user, database } = await step('read the stack configuration', postgres)
  if (await envValue('DEMO_QUICK_LOGIN') === 'true') {
    throw new Error('DEMO_QUICK_LOGIN is on for this stack; a clean slate school must not offer one-click sign-in')
  }
  await step('stop the web and backend containers', () => dc('stop', 'web', 'backend'))
  await step('empty the attachment store', async () => {
    // Stored files outlive the database, so they go before it does. A
    // throwaway container mounts the volume, so this works whether or not
    // the backend is running.
    await dc('run', '--rm', '--no-deps', '--entrypoint', 'sh', 'backend', '-c',
      'rm -rf /app/uploads/* /app/uploads/.[!.]* 2>/dev/null; exit 0')
  })
  await step('recreate the database', async () => {
    // psql runs inside the db container, so the password never leaves it.
    // Each -c is its own transaction: DROP DATABASE cannot run inside one.
    await dc('exec', '-T', 'db', 'psql', '-v', 'ON_ERROR_STOP=1', '-U', user, '-d', 'postgres',
      '-c', `DROP DATABASE IF EXISTS "${database}" WITH (FORCE)`,
      '-c', `CREATE DATABASE "${database}" OWNER "${user}"`)
  })
  await step(build ? 'build and start the stack' : 'start the stack', () =>
    dc('up', '-d', ...(build ? ['--build'] : []), 'backend', 'web'))
  await step('wait for the migrations and a healthy API', () => waitForHealth())
  for (const person of admins) {
    await step(`create ${person.email}`, () => dc('exec', '-T', '-e', `NEW_USER_PASSWORD=${adminPassword}`,
      'backend', '/app/create-user', '-email', person.email, '-role', 'admin',
      '-name', person.name, '-must-change-password'))
  }
  return { admins, baseURL }
}

if (import.meta.url === `file://${process.argv[1]}` || process.argv[1]?.endsWith('full-school-slate.mjs')) {
  await cleanSlate()
  console.log(`\nClean slate ready at ${baseURL}: an empty school and ${admins.length} administrators who must change their password.`)
}
