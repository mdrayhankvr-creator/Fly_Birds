import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  ApiError, confirmRecoveryEmailByCode, getRecoveryEmail, setRecoveryEmail,
  type RecoveryEmailState,
} from '../api/client'
import { useAuth } from '../auth/AuthProvider'
import { Icon } from '../components/icons'
import { ui } from './attendanceUi'

// The recovery email on the account, in "My account".
//
// This is the only way a student who signs in with a Student ID can ever
// reset their own password: there is no mailbox on their account, so "forgot
// password" has nowhere to send a link and the office has to do it by hand.
//
// The card is honest about the one thing people skip: an address that has not
// been confirmed does nothing at all. So the state is always on screen — the
// address, whether it is confirmed, and what to do if it is not — rather than
// a form that looks finished the moment it is submitted.

const errorKeys: Record<string, string> = {
  invalid_recovery_email: 'reEmailErrorInvalid',
  invalid_current_password: 'reEmailErrorPassword',
  recovery_email_unchanged: 'reEmailErrorSame',
  recovery_email_rate_limited: 'reEmailErrorLimited',
  invalid_recovery_verification: 'reEmailErrorCode',
  recovery_email_unavailable: 'reEmailUnavailable',
}

const messageFor = (cause: unknown) =>
  cause instanceof ApiError ? errorKeys[cause.code] ?? 'reEmailErrorGeneric' : 'reEmailErrorGeneric'

// expiryLabel is the wall-clock time the link and code stop working, which is
// easier to act on than "in 28 minutes" on a page nobody is watching.
function expiryLabel(iso: string | undefined, language: string): string {
  if (!iso) return ''
  const when = new Date(iso)
  if (Number.isNaN(when.getTime())) return ''
  return when.toLocaleTimeString(language === 'bn' ? 'bn-BD' : 'en-GB', { hour: '2-digit', minute: '2-digit' })
}

export function RecoveryEmailCard() {
  const { t, i18n } = useTranslation()
  const { accessToken, renew, expire } = useAuth()
  const client = useQueryClient()
  const [editing, setEditing] = useState(false)
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [sentTo, setSentTo] = useState('')

  // withToken runs a call with a fresh access token if the current one has
  // just expired, the way the other cards on this page do.
  async function withToken<T>(call: (token: string) => Promise<T>): Promise<T> {
    if (!accessToken) {
      expire()
      throw new ApiError(401, 'invalid_session')
    }
    try {
      return await call(accessToken)
    } catch (cause) {
      if (!(cause instanceof ApiError) || cause.status !== 401) throw cause
      return call(await renew())
    }
  }

  const state = useQuery<RecoveryEmailState>({
    queryKey: ['auth', 'recovery-email'],
    queryFn: () => withToken(getRecoveryEmail),
    staleTime: 30_000,
  })

  const refresh = () => client.invalidateQueries({ queryKey: ['auth', 'recovery-email'] })

  const save = useMutation({
    mutationFn: () => withToken(token => setRecoveryEmail(token, email.trim(), password, i18n.language)),
    onSuccess: (result) => {
      setSentTo(result.email ?? email.trim())
      setEditing(false)
      setPassword('')
      setCode('')
      void refresh()
    },
    onError: (cause) => {
      if (cause instanceof ApiError && cause.status === 401) return expire()
      setError(messageFor(cause))
    },
  })

  const confirm = useMutation({
    mutationFn: () => withToken(token => confirmRecoveryEmailByCode(token, code)),
    onSuccess: () => {
      setCode('')
      setSentTo('')
      void refresh()
    },
    onError: (cause) => {
      if (cause instanceof ApiError && cause.status === 401) return expire()
      setError(messageFor(cause))
    },
  })

  function submit(event: FormEvent) {
    event.preventDefault()
    setError('')
    save.mutate()
  }

  function submitCode(event: FormEvent) {
    event.preventDefault()
    setError('')
    confirm.mutate()
  }

  // The school may have no mail relay. Then an address could never be
  // confirmed and would do nothing, so the card says so instead of offering a
  // field that leads nowhere.
  if (state.data && !state.data.available) {
    return <div className="mt-6 border-t border-slate-100 pt-5">
      <h3 className={ui.sectionTitle}>{t('reEmailTitle')}</h3>
      <p className="mt-2 flex gap-3 rounded-xl border border-amber-200 bg-amber-50 p-3 text-sm leading-6 text-amber-900">
        <Icon name="mail" className="mt-0.5 h-5 w-5 shrink-0" />{t('reEmailUnavailable')}
      </p>
    </div>
  }

  const current = state.data
  const verified = current?.verified === true
  const address = current?.email ?? ''
  const expires = expiryLabel(current?.pending_expires_at, i18n.language)

  return <div className="mt-6 border-t border-slate-100 pt-5">
    <h3 className={ui.sectionTitle} id="recovery-email">{t('reEmailTitle')}</h3>
    <p className="mt-2 text-sm leading-6 text-slate-600">{t('reEmailIntro')}</p>

    {state.isPending && <p className="mt-3 text-sm text-slate-500">{t('reEmailCodeChecking')}</p>}

    {current && !editing && <div className="mt-4 space-y-3">
      {address === ''
        ? <p className="text-sm text-slate-600">{t('reEmailNone')}</p>
        : <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-3">
            <p className={ui.label}>{t('reEmailCurrent')}</p>
            <p className="mt-1 flex flex-wrap items-center gap-2">
              <span className="break-all text-sm font-semibold text-slate-900">{address}</span>
              {verified
                ? <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-xs font-semibold text-emerald-800"><Icon name="check" className="h-3.5 w-3.5" />{t('reEmailConfirmed')}</span>
                : <span className="inline-flex items-center gap-1 rounded-full bg-amber-100 px-2 py-0.5 text-xs font-semibold text-amber-900"><Icon name="clock" className="h-3.5 w-3.5" />{t('reEmailUnconfirmed')}</span>}
            </p>
          </div>}

      {sentTo !== '' && <p role="status" className="rounded-xl border border-sky-200 bg-sky-50 p-3 text-sm leading-6 text-sky-900">{t('reEmailSent', { email: sentTo })}</p>}

      {address !== '' && !verified && <div className="rounded-xl border border-amber-200 bg-amber-50 p-3">
        <p className="text-sm leading-6 text-amber-900">{t('reEmailUnconfirmedHelp')}</p>
        {expires !== '' && <p className="mt-1 text-xs text-amber-800">{t('reEmailExpires', { time: expires })}</p>}
        {/* The code is the fallback for a mail client that swallowed the
            link, so it sits with the explanation rather than in its own box. */}
        <form className="mt-3 sm:flex sm:items-end sm:gap-3" onSubmit={submitCode}>
          <div className="min-w-0 sm:w-48">
            <label htmlFor="recovery-code" className={ui.label}>{t('reEmailCodeLabel')}</label>
            <input id="recovery-code" className={`${ui.field} font-mono tracking-[0.3em]`} inputMode="numeric" autoComplete="one-time-code"
              maxLength={8} value={code} onChange={event => setCode(event.target.value)} />
          </div>
          <button type="submit" className={`${ui.secondary} mt-3 w-full sm:mt-0 sm:w-auto`} disabled={confirm.isPending || code.trim() === ''}>
            {t(confirm.isPending ? 'reEmailCodeChecking' : 'reEmailCodeSubmit')}
          </button>
        </form>
      </div>}

      {confirm.isSuccess && <p role="status" className="rounded-xl border border-emerald-200 bg-emerald-50 p-3 text-sm leading-6 text-emerald-800">{t('reEmailCodeDone')}</p>}
      {error !== '' && <p role="alert" className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-sm text-rose-800">{t(error)}</p>}

      <button type="button" className={ui.secondary} onClick={() => { setEditing(true); setError(''); setEmail(address); setSentTo('') }}>
        <Icon name="mail" className="h-4 w-4" />{t(address === '' ? 'reEmailAdd' : 'reEmailChange')}
      </button>
    </div>}

    {editing && <form className="mt-4 space-y-4" onSubmit={submit} noValidate>
      <div>
        <label htmlFor="recovery-email-field" className={ui.label}>{t('reEmailField')}</label>
        <input id="recovery-email-field" className={ui.field} type="email" autoComplete="email" autoCapitalize="none" spellCheck={false}
          required maxLength={254} aria-describedby="recovery-email-hint" value={email} onChange={event => setEmail(event.target.value)} />
        <p id="recovery-email-hint" className="mt-1 text-xs leading-5 text-slate-500">{t('reEmailFieldHint')}</p>
      </div>
      <div>
        <label htmlFor="recovery-email-password" className={ui.label}>{t('reEmailPassword')}</label>
        <input id="recovery-email-password" className={ui.field} type="password" autoComplete="current-password"
          required maxLength={72} aria-describedby="recovery-password-hint" value={password} onChange={event => setPassword(event.target.value)} />
        <p id="recovery-password-hint" className="mt-1 text-xs leading-5 text-slate-500">{t('reEmailPasswordHint')}</p>
      </div>
      {error !== '' && <p role="alert" className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-sm text-rose-800">{t(error)}</p>}
      <div className="flex flex-wrap gap-3">
        <button type="submit" className={ui.primary} disabled={save.isPending || email.trim() === '' || password === ''}>
          <Icon name="mail" className="h-4 w-4" />{t(save.isPending ? 'reEmailSending' : 'reEmailSubmit')}
        </button>
        <button type="button" className={ui.quiet} onClick={() => { setEditing(false); setError(''); setPassword('') }}>{t('reEmailCancel')}</button>
      </div>
    </form>}
  </div>
}
