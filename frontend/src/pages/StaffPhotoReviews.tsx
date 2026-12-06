import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { approveStaffPhoto, getStaffPhotoReviewImage, getStaffPhotoReviews, rejectStaffPhoto, type StaffPhotoReview } from '../api/staffProfile'
import { Icon } from '../components/icons'
import { CardTitle, EmptyState, Notice, Skeleton, ui } from './attendanceUi'
import { usePeopleApi } from './peopleShared'

// Staff photos waiting for approval: the head teacher and the administrator
// see every one. Approving puts the photo into use wherever that person
// appears — the header, their profile, the staff list, the routine cards and
// the documents that print a staff photo; rejecting needs a reason, which the
// member of staff sees on their own profile.

const quickReasons = ['uxReasonFace', 'uxReasonBackground', 'uxReasonOthers', 'uxReasonOld'] as const
const MAX_REASON = 300

function StaffReviewRow({ item, onDone }: { item: StaffPhotoReview; onDone: (text: string) => Promise<void> }) {
  const { t, i18n } = useTranslation()
  const authorized = usePeopleApi()
  const image = useQuery({ queryKey: ['staff', 'review-image', item.employee_id, item.submitted_at], queryFn: () => authorized(token => getStaffPhotoReviewImage(token, item.employee_id)), retry: false })
  const [url, setUrl] = useState('')
  const [rejecting, setRejecting] = useState(false)
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    if (!image.data) { setUrl(''); return }
    const next = URL.createObjectURL(image.data); setUrl(next)
    return () => URL.revokeObjectURL(next)
  }, [image.data])
  const name = i18n.language === 'bn' && item.name_bn ? item.name_bn : item.name_en
  const place = [item.designation, t(item.kind === 'teacher' ? 'stReviewKindTeacher' : 'stReviewKindStaff')].filter(Boolean).join(' · ')
  const when = new Intl.DateTimeFormat(i18n.language === 'bn' ? 'bn-BD' : 'en-GB', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Dhaka' }).format(new Date(item.submitted_at))
  async function act(kind: 'approve' | 'reject') {
    setBusy(true); setError('')
    try {
      if (kind === 'approve') await authorized(token => approveStaffPhoto(token, item.employee_id))
      else await authorized(token => rejectStaffPhoto(token, item.employee_id, reason.trim()))
      await onDone(t(kind === 'approve' ? 'uxReviewApproved' : 'uxReviewRejected', { name }))
    } catch (cause) {
      setError(t(cause instanceof ApiError && cause.code === 'not_pending' ? 'uxReviewGone' : 'uxReviewFailed'))
      setBusy(false)
    }
  }
  return <li className="rounded-2xl border border-slate-200 bg-white p-4" data-staff-photo-review={item.employee_id}>
    <div className="flex flex-col gap-4 sm:flex-row">
      <div className="h-40 w-40 shrink-0 overflow-hidden rounded-xl bg-slate-100 ring-1 ring-slate-200">
        {url ? <img src={url} alt={t('uxReviewPhotoOf', { name })} className="h-full w-full object-cover" /> : <span className="grid h-full place-items-center text-xs text-slate-500">{image.isError ? t('uxReviewNoImage') : '…'}</span>}
      </div>
      <div className="min-w-0 flex-1 space-y-2">
        <p className="text-lg font-bold text-slate-900" style={{ overflowWrap: 'anywhere' }}>{name}</p>
        <p className="text-sm text-slate-600">{place}</p>
        <p className="text-xs text-slate-600">{t('uxReviewSent', { date: when })}{item.has_photo ? ` · ${t('uxReviewReplaces')}` : ''}</p>
        {error && <Notice tone="error">{error}</Notice>}
        {!rejecting ? <div className="flex flex-wrap gap-2">
          <button type="button" className={ui.primary} disabled={busy} onClick={() => void act('approve')} data-approve-staff-photo><Icon name="check" className="h-4 w-4" />{t('uxReviewApprove')}</button>
          <button type="button" className={ui.secondary} disabled={busy} onClick={() => setRejecting(true)}>{t('uxReviewReject')}</button>
        </div> : <form className="space-y-2" onSubmit={e => { e.preventDefault(); if (reason.trim()) void act('reject') }}>
          <div className="flex flex-wrap gap-1.5" role="group" aria-label={t('uxReviewQuickReasons')}>
            {quickReasons.map(key => <button key={key} type="button" className="rounded-full border border-slate-300 bg-white px-3 py-1 text-xs font-semibold text-slate-800 hover:bg-slate-50" onClick={() => setReason(t(key))}>{t(key)}</button>)}
          </div>
          <label className={ui.label}>{t('stReviewReason')}
            <textarea className={`${ui.field} min-h-20`} required maxLength={MAX_REASON} value={reason} onChange={e => setReason(e.target.value)} data-reject-staff-reason /></label>
          <div className="flex flex-wrap gap-2">
            <button className={ui.danger} disabled={busy || !reason.trim()}>{t('uxReviewSendReject')}</button>
            <button type="button" className={ui.secondary} disabled={busy} onClick={() => { setRejecting(false); setReason('') }}>{t('cancel')}</button>
          </div>
        </form>}
      </div>
    </div>
  </li>
}

export function StaffPhotoReviews() {
  const { t } = useTranslation()
  const authorized = usePeopleApi()
  const cache = useQueryClient()
  const reviews = useQuery({ queryKey: ['staff', 'photo-reviews'], queryFn: () => authorized(token => getStaffPhotoReviews(token)), retry: false })
  const [message, setMessage] = useState('')
  // Only those who may review staff photos see this at all; for anyone else
  // the server refuses and the section stays out of the way.
  if (reviews.isError && reviews.error instanceof ApiError && (reviews.error.status === 403 || reviews.error.code === 'module_disabled')) return null
  async function done(text: string) {
    setMessage(text)
    // The approved photo is now the one in use, so every surface that shows
    // this person is asked again.
    for (const queryKey of [['staff', 'photo-reviews'], ['staff', 'employees'], ['staff-profile'], ['avatar'], ['routine'], ['ms', 'class-teachers']]) await cache.invalidateQueries({ queryKey })
  }
  return <section className={`${ui.card} p-4 sm:p-6`} aria-labelledby="staff-photo-reviews" data-staff-photo-reviews>
    <CardTitle id="staff-photo-reviews" icon="camera">{t('stReviewTitle')}</CardTitle>
    <p className="mt-1 text-sm text-slate-600">{t('stReviewIntro')}</p>
    {message && <div className="mt-3"><Notice tone="success">{message}</Notice></div>}
    <div className="mt-4">
      {reviews.isPending ? <Skeleton rows={2} /> : reviews.isError ? <Notice tone="error">{t('stReviewLoadError')}</Notice>
        : reviews.data.items.length === 0 ? <EmptyState icon="camera" title={t('stReviewNone')}>{t('stReviewNoneHelp')}</EmptyState>
        : <ul className="space-y-3">{reviews.data.items.map(item => <StaffReviewRow key={item.employee_id} item={item} onDone={done} />)}</ul>}
    </div>
  </section>
}
