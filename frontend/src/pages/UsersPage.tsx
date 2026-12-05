import { confirmAction } from '../components/ConfirmDialog'
import { useState, type FormEvent } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ApiError, clearUserRecoveryEmail, createUser, getUser, getUsers, isPlaceholderEmail, setUserRole, signInName, setUserStatus, updateUser, type ManagedUser, type NewUser } from '../api/client'
import { useAuth } from '../auth/AuthProvider'
import { resetUserPassword, type PasswordReset } from '../api/account'
import { PasswordSlip } from './PasswordSlip'
import { Icon } from '../components/icons'
import { CardTitle, ui, PageHeader, Notice, Skeleton, EmptyState, StatusBadge } from './attendanceUi'

const roles = ['admin', 'head_teacher', 'teacher', 'student', 'guardian', 'accountant']
// Families use the student's account, so new accounts cannot be given the
// guardian role. It stays in the filter so existing guardian logins can be found.
const assignableRoles = roles.filter(role => role !== 'guardian')
const inputClass = ui.field

export function UsersPage({ permissions }: { permissions: string[] }) {
  const { t } = useTranslation()
  const { accessToken, renew, expire, user: me } = useAuth()
  const [reset, setReset] = useState<PasswordReset | null>(null)
  const queryClient = useQueryClient()
  // Another page can open the list on one account (?search=email).
  const [search, setSearch] = useState(() => new URLSearchParams(window.location.search).get('search')?.slice(0, 100) ?? '')
  const [roleFilter, setRoleFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [page, setPage] = useState(1)
  const [selectedId, setSelectedId] = useState('')
  const [newUser, setNewUser] = useState<NewUser>({ email: '', display_name: '', role: 'teacher', password: '' })
  const [edit, setEdit] = useState<{ email: string; display_name: string } | null>(null)
  const [chosenRole, setChosenRole] = useState('')
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const canCreate = permissions.includes('users:create') && permissions.includes('permissions:manage')
  const canUpdate = permissions.includes('users:update')
  const canAssign = permissions.includes('permissions:manage')

  async function authorized<T>(request: (token: string) => Promise<T>): Promise<T> {
    if (!accessToken) throw new ApiError(401, 'unauthorized')
    try { return await request(accessToken) }
    catch (cause) {
      if (cause instanceof ApiError && cause.status === 401) {
        try { return await request(await renew()) }
        catch (retryCause) { if (retryCause instanceof ApiError && retryCause.status === 401) expire(); throw retryCause }
      }
      throw cause
    }
  }

  const params = new URLSearchParams({ page: String(page), page_size: '10', search })
  if (roleFilter) params.set('role', roleFilter)
  if (statusFilter) params.set('status', statusFilter)
  const users = useQuery({ queryKey: ['users', params.toString()], queryFn: () => authorized((token) => getUsers(token, params)), retry: false })
  const selected = useQuery({ queryKey: ['user', selectedId], enabled: !!selectedId, queryFn: () => authorized((token) => getUser(token, selectedId)), retry: false })

  function selectUser(user: ManagedUser) { setReset(null); setSelectedId(user.id); setEdit({ email: user.email, display_name: user.display_name }); setChosenRole(user.role); setError(''); setMessage('') }
  async function run(action: () => Promise<unknown>) {
    setBusy(true); setError(''); setMessage('')
    try {
      await action()
      setMessage(t('userSaved'))
      await Promise.all([queryClient.invalidateQueries({ queryKey: ['users'] }), queryClient.invalidateQueries({ queryKey: ['user'] }), queryClient.invalidateQueries({ queryKey: ['dashboard'] })])
    } catch (cause) {
      setError(cause instanceof ApiError && cause.code === 'last_admin' ? t('lastAdminError') : cause instanceof ApiError && cause.code === 'duplicate_email' ? t('duplicateEmail') : t('userSaveError'))
    } finally { setBusy(false) }
  }
  function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const input = { ...newUser }
    if (!input.display_name.trim() || new TextEncoder().encode(input.password).length < 12 || new TextEncoder().encode(input.password).length > 72) { setError(t('invalidUserForm')); return }
    void run(async () => { const created = await authorized((token) => createUser(token, input)); setNewUser({ email: '', display_name: '', role: 'teacher', password: '' }); selectUser(created) })
  }
  function update(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!selectedId || !edit) return
    void run(() => authorized((token) => updateUser(token, selectedId, edit)))
  }
  async function changeStatus(user: ManagedUser) {
    if (!(await confirmAction(t(user.is_active ? 'confirmDeactivate' : 'confirmActivate', { name: user.display_name })))) return
    void run(() => authorized((token) => setUserStatus(token, user.id, !user.is_active)))
  }
  // Reset another account's password; the temporary one is shown once.
  async function resetPassword(user: ManagedUser) {
    if (!(await confirmAction(t('c4ResetConfirm', { name: user.display_name || signInName(user) }), { tone: 'danger', confirmLabel: t('c4ResetPassword') }))) return
    setBusy(true); setError(''); setMessage(''); setReset(null)
    try { setReset(await authorized(token => resetUserPassword(token, user.id))) }
    catch (cause) { setError(cause instanceof ApiError && cause.code === 'own_password' ? t('c4OwnReset') : t('userSaveError')) }
    finally { setBusy(false) }
  }
  // Clear a wrong or stale recovery email. The account can add another one
  // itself afterwards; until it does, only the office can reset its password.
  async function clearRecovery(user: ManagedUser) {
    if (!(await confirmAction(t('reAdminClearConfirm'), { tone: 'danger', confirmLabel: t('reAdminClear') }))) return
    setBusy(true); setError(''); setMessage('')
    try {
      await authorized(token => clearUserRecoveryEmail(token, user.id))
      setMessage(t('reAdminCleared'))
      await Promise.all([queryClient.invalidateQueries({ queryKey: ['users'] }), queryClient.invalidateQueries({ queryKey: ['user'] })])
    } catch { setError(t('reAdminClearFailed')) }
    finally { setBusy(false) }
  }
  async function changeRole(user: ManagedUser) {
    if (!(await confirmAction(t('confirmRole', { name: user.display_name, role: chosenRole })))) return
    void run(() => authorized((token) => setUserRole(token, user.id, chosenRole)))
  }

  return <div className="space-y-6">
    <PageHeader eyebrow={t('administration')} title={t('usersHeading')} description={t('usersDescription')} />
    {message && <Notice tone="success">{message}</Notice>}
    {error && <Notice tone="error">{error}</Notice>}
    <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1.7fr)_minmax(18rem,1fr)]">
      <div className="min-w-0 space-y-6">
    <section className={`${ui.card} p-4 sm:p-6`}>
      <CardTitle icon="users">{t('userDirectory')}</CardTitle>
      <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <label className={ui.label}>{t('search')}<input className={inputClass} value={search} maxLength={100} onChange={(e) => { setPage(1); setSearch(e.target.value) }} /></label>
        <label className={ui.label}>{t('role')}<select className={inputClass} value={roleFilter} onChange={(e) => { setPage(1); setRoleFilter(e.target.value) }}><option value="">{t('allRoles')}</option>{roles.map((role) => <option key={role} value={role}>{t(`role_${role}`)}</option>)}</select></label>
        <label className={ui.label}>{t('status')}<select className={inputClass} value={statusFilter} onChange={(e) => { setPage(1); setStatusFilter(e.target.value) }}><option value="">{t('allStatuses')}</option><option value="active">{t('active')}</option><option value="inactive">{t('inactive')}</option></select></label>
      </div>
      {users.isPending ? <div className="mt-5"><Skeleton rows={4} /></div> : users.isError ? <div className="mt-5"><Notice tone="error">{t('loadUsersError')}</Notice></div> : users.data.items.length === 0 ? <div className="mt-5"><EmptyState icon="users" title={t('noUsers')} /></div> : <div className="mt-5 w-full overflow-x-auto"><table className="ds-cards min-w-[30rem] w-full text-left text-sm"><thead><tr className="text-xs uppercase tracking-wide text-slate-500"><th className={ui.th}>{t('displayName')}</th><th className={ui.th}>{t('role')}</th><th className={ui.th}>{t('status')}</th><th className={ui.th}><span className="sr-only">{t('details')}</span></th></tr></thead><tbody>{users.data.items.map((user) => <tr key={user.id} className={selectedId === user.id ? 'bg-[var(--brand-soft)]' : ''}><td className={ui.td}><span className="block font-semibold text-slate-900">{user.display_name || '—'}</span><span className="block text-xs text-slate-600">{user.login_id && isPlaceholderEmail(user.email) ? <>{t('c5SignInId')}: <span className="font-mono">{user.login_id}</span></> : user.email}</span></td><td className={ui.td}>{t(`role_${user.role}`)}</td><td className={ui.td}><StatusBadge tone={user.is_active ? 'present' : 'unmarked'}>{t(user.is_active ? 'active' : 'inactive')}</StatusBadge></td><td className={`${ui.td} text-right`}><button type="button" className={ui.ghost} aria-label={`${t('view')} ${user.display_name || signInName(user)}`} onClick={() => selectUser(user)}>{t('view')}</button></td></tr>)}</tbody></table></div>}
      {(users.data?.total || 0) > 10 && <div className="mt-5 border-t border-slate-100 pt-4 flex items-center justify-between gap-2 text-sm"><button disabled={page <= 1 || users.isPending} onClick={() => setPage(page - 1)} className={ui.secondary}>{t('previous')}</button><span>{t('pageOf', { page, total: Math.max(1, Math.ceil((users.data?.total || 0) / 10)) })}</span><button disabled={users.isPending || !users.data || page * 10 >= users.data.total} onClick={() => setPage(page + 1)} className={ui.secondary}>{t('next')}</button></div>}
    </section>
    {selectedId && <section className={`${ui.card} p-4 sm:p-6`}><CardTitle icon="user">{t('userDetails')}</CardTitle>
      {selected.isPending ? <p role="status">{t('loadingUsers')}</p> : selected.isError ? <p role="alert">{t('loadUsersError')}</p> : <div className="mt-4 space-y-4"><p className="break-all text-sm text-slate-600">{selected.data.id}</p><p>{t('status')}: {t(selected.data.is_active ? 'active' : 'inactive')}</p>
        {canUpdate && edit && <form onSubmit={update} className="grid grid-cols-1 gap-3 sm:grid-cols-2"><label className={ui.label}>{t('displayName')}<input className={inputClass} required maxLength={160} value={edit.display_name} onChange={(e) => setEdit({ ...edit, display_name: e.target.value })} /></label><label className={ui.label}>{t('email')}<input className={inputClass} type="email" required maxLength={254} value={edit.email} onChange={(e) => setEdit({ ...edit, email: e.target.value })} /></label><button disabled={busy} className={`${ui.primary} sm:justify-self-start`}>{t('saveChanges')}</button></form>}
        <div className="flex flex-wrap items-end gap-3">{canAssign && <label className={ui.label}>{t('role')}<select className={inputClass} value={chosenRole} onChange={(e) => setChosenRole(e.target.value)}>{(chosenRole === 'guardian' ? roles : assignableRoles).map((role) => <option key={role} value={role}>{t(`role_${role}`)}</option>)}</select></label>}{canAssign && chosenRole !== selected.data.role && <button disabled={busy} onClick={() => changeRole(selected.data)} className={ui.secondary}>{t('assignRole')}</button>}{canUpdate && <button disabled={busy} onClick={() => changeStatus(selected.data)} className={ui.secondary}>{t(selected.data.is_active ? 'deactivate' : 'activate')}</button>}{canUpdate && selected.data.id !== me?.id && <button type="button" disabled={busy} onClick={() => void resetPassword(selected.data)} className={ui.danger}><Icon name="lock" className="h-4 w-4" />{t('c4ResetPassword')}</button>}</div>
        {/* Whether the account can recover itself. An unconfirmed address
            is the usual reason a reset link never arrives, so it is shown
            plainly, with the one thing the office can do about a wrong one. */}
        <div className="border-t border-slate-100 pt-4">
          <p className={ui.label}>{t('reAdminRecovery')}</p>
          {selected.data.recovery_email
            ? <div className="mt-1 space-y-2">
                <p className="flex flex-wrap items-center gap-2">
                  <span className="break-all text-sm text-slate-900">{selected.data.recovery_email}</span>
                  <StatusBadge tone={selected.data.recovery_email_verified ? 'present' : 'late'}>{t(selected.data.recovery_email_verified ? 'reAdminConfirmed' : 'reAdminUnconfirmed')}</StatusBadge>
                </p>
                {!selected.data.recovery_email_verified && <p className="text-xs leading-5 text-slate-600">{t('reAdminUnconfirmedHelp')}</p>}
                {canUpdate && <button type="button" disabled={busy} onClick={() => void clearRecovery(selected.data)} className={ui.secondary}><Icon name="mail" className="h-4 w-4" />{t(busy ? 'reAdminClearing' : 'reAdminClear')}</button>}
              </div>
            : <p className="mt-1 text-sm text-slate-600">{t('reAdminNone')}</p>}
        </div>
        {reset && reset.user.id === selected.data.id && <div className="space-y-3"><Notice tone="success">{t('c4ResetDone', { count: reset.sessions_revoked })}</Notice><PasswordSlip name={reset.user.display_name} email={reset.user.email} loginId={reset.user.login_id} password={reset.temporary_password} expiresAt={reset.password_expires_at} /><button type="button" className={`${ui.primary} print:hidden`} onClick={() => window.print()}><Icon name="print" className="h-4 w-4" />{t('c4PrintSlip')}</button></div>}
      </div>}
    </section>}
      </div>
    {canCreate && <form onSubmit={create} className={`${ui.card} grid gap-4 p-4 sm:p-6 lg:sticky lg:top-24`}>
      <CardTitle icon="plus">{t('createUser')}</CardTitle>
      <label className={ui.label}>{t('displayName')}<input className={inputClass} required maxLength={160} value={newUser.display_name} onChange={(e) => setNewUser({ ...newUser, display_name: e.target.value })} /></label>
      <label className={ui.label}>{t('email')}<input className={inputClass} type="email" required maxLength={254} value={newUser.email} onChange={(e) => setNewUser({ ...newUser, email: e.target.value })} /></label>
      <label className={ui.label}>{t('role')}<select className={inputClass} value={newUser.role} onChange={(e) => setNewUser({ ...newUser, role: e.target.value })}>{assignableRoles.map((role) => <option key={role} value={role}>{t(`role_${role}`)}</option>)}</select></label>
      <label className={ui.label}>{t('initialPassword')}<input className={inputClass} type="password" minLength={12} required autoComplete="new-password" value={newUser.password} onChange={(e) => setNewUser({ ...newUser, password: e.target.value })} /></label>
      <p className="text-sm leading-6 text-slate-600">{t('provisioningLimit')}</p>
      <button disabled={busy} className={`${ui.primary} justify-self-start`}>{t('createUser')}</button>
    </form>}
    </div>
  </div>
}
