import { useEffect, useState, type CSSProperties, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  ApiError, getSchoolGrading, getSchoolModules, getSchoolSettings, putSchoolGrading,
  putSchoolSettings, schoolDetailKeys, type GradeBand, type SchoolSettingsInput,
} from '../api/client'
import { Link } from 'react-router'
import { useAuth } from '../auth/AuthProvider'
import { CardTitle, ui, PageHeader } from './attendanceUi'
import { LandingPhotos } from './LandingPhotos'
import { isUploadedLogo, LogoField } from './LogoField'
import { PublicPageEditor } from './PublicPageEditor'

const colorPattern = /^#[0-9a-fA-F]{6}$/
function readableOnWhite(value: string): boolean {
  if (!colorPattern.test(value)) return false
  const channel = (part: string) => {
    const value = parseInt(part, 16) / 255
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  }
  const luminance = 0.2126 * channel(value.slice(1, 3)) + 0.7152 * channel(value.slice(3, 5)) + 0.0722 * channel(value.slice(5, 7))
  return 1.05 / (luminance + 0.05) >= 4.5
}
const inputClass = ui.field
const labelClass = ui.label

function FormField({ label, children }: { label: string; children: React.ReactNode }) {
  return <label className={labelClass}>{label}{children}</label>
}

export function SchoolSettingsPage({ permissions }: { permissions: string[] }) {
  const { t, i18n } = useTranslation()
  const { accessToken, renew, expire } = useAuth()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<SchoolSettingsInput | null>(null)
  const [bands, setBands] = useState<GradeBand[] | null>(null)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const canEditSettings = permissions.includes('school_settings:update')
  const canReadGrading = permissions.includes('grading:read')
  const canEditGrading = permissions.includes('grading:update')
  const canReadModules = permissions.includes('modules:read')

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

  const settings = useQuery({ queryKey: ['school', 'settings'], queryFn: () => authorized(getSchoolSettings), retry: false })
  const grading = useQuery({ queryKey: ['school', 'grading'], queryFn: () => authorized(getSchoolGrading), enabled: canReadGrading, retry: false })
  const modules = useQuery({ queryKey: ['school', 'modules'], queryFn: () => authorized(getSchoolModules), enabled: canReadModules, retry: false })

  useEffect(() => {
    if (settings.data) {
      const { updated_at: _updatedAt, logo_palette_primary: _palettePrimary, logo_palette_accent: _paletteAccent, ...fields } = settings.data
      void _palettePrimary; void _paletteAccent
      const general: Record<string, unknown> = { ...fields }
      for (const key of schoolDetailKeys) delete general[key]
      setDraft(general as SchoolSettingsInput)
    }
  }, [settings.data])
  useEffect(() => { if (grading.data) setBands(grading.data.map((band) => ({ ...band }))) }, [grading.data])

  const saveSettings = useMutation({
    mutationFn: (value: SchoolSettingsInput) => authorized((token) => putSchoolSettings(token, value)),
    onSuccess: async () => {
      setError(''); setNotice(t('schoolSaved'))
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['school', 'settings'] }),
        queryClient.invalidateQueries({ queryKey: ['school', 'branding'] }),
        // The public page editor shows the same address, phone and email.
        queryClient.invalidateQueries({ queryKey: ['school', 'public-page'] }),
      ])
    },
    onError: () => { setNotice(''); setError(t('schoolSaveError')) },
  })
  const saveGrading = useMutation({
    mutationFn: (value: GradeBand[]) => authorized((token) => putSchoolGrading(token, value)),
    onSuccess: async () => { setError(''); setNotice(t('gradingSaved')); await queryClient.invalidateQueries({ queryKey: ['school', 'grading'] }) },
    onError: () => { setNotice(''); setError(t('schoolSaveError')) },
  })
  function setField<Key extends keyof SchoolSettingsInput>(key: Key, value: SchoolSettingsInput[Key]) {
    setDraft((current) => current ? { ...current, [key]: value } : current)
  }
  function resetDrafts() {
    if (settings.data) {
      const { updated_at: _updatedAt, logo_palette_primary: _palettePrimary, logo_palette_accent: _paletteAccent, ...fields } = settings.data
      void _palettePrimary; void _paletteAccent
      const general: Record<string, unknown> = { ...fields }
      for (const key of schoolDetailKeys) delete general[key]
      setDraft(general as SchoolSettingsInput)
    }
    if (grading.data) setBands(grading.data.map((band) => ({ ...band })))
    setError(''); setNotice('')
  }
  function submitSettings(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!draft) return
    if (!readableOnWhite(draft.primary_color) || !readableOnWhite(draft.secondary_color)) {
      setError(t('schoolValidationError')); return
    }
    if ((draft.weekly_off_days ?? []).length > 6) {
      setError(t('afOffDaysTooMany')); return
    }
    setError(''); setNotice(''); saveSettings.mutate(draft)
  }
  function submitGrading(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!bands) return
    const sorted = [...bands].sort((a, b) => a.min_marks - b.min_marks)
    if (sorted.length === 0 || sorted[0].min_marks !== 0 || sorted[sorted.length - 1].max_marks !== 100 ||
      sorted.some((band, index) => !band.grade.trim() || !Number.isInteger(band.min_marks) || !Number.isInteger(band.max_marks) ||
        band.min_marks > band.max_marks || band.gpa < 0 || band.gpa > 5 || !Number.isFinite(band.gpa) ||
        (index > 0 && band.min_marks !== sorted[index - 1].max_marks + 1))) {
      setError(t('gradingValidationError')); return
    }
    setError(''); setNotice(''); saveGrading.mutate(bands)
  }

  const previewStyle = draft ? {
    '--brand-primary': colorPattern.test(draft.primary_color) ? draft.primary_color : '#0F766E',
    '--brand-secondary': colorPattern.test(draft.secondary_color) ? draft.secondary_color : '#334155',
  } as CSSProperties : undefined
  const previewLogo = draft?.logo_url && (/^https:\/\/[^\s]+\.(png|jpe?g|webp)$/i.test(draft.logo_url) || isUploadedLogo(draft.logo_url))
  const loading = settings.isPending || (canReadGrading && grading.isPending) || (canReadModules && modules.isPending)
  const loadError = settings.isError || grading.isError || modules.isError

  return <section className="space-y-8">
    <PageHeader eyebrow={t('administration')} title={t('schoolSettings')} description={t('schoolSettingsDescription')} />
    {loading && <p role="status">{t('loadingSettings')}</p>}
    {loadError && <p role="alert" className="rounded-lg bg-rose-50 p-4 text-rose-800">{t('schoolLoadError')} <button type="button" className={ui.ghost} onClick={() => { void settings.refetch(); if (canReadGrading) void grading.refetch(); if (canReadModules) void modules.refetch() }}>{t('reload')}</button></p>}
    {notice && <p role="status" className="rounded-lg bg-emerald-50 p-4 text-emerald-800">{notice}</p>}
    {error && <p role="alert" className="rounded-lg bg-rose-50 p-4 text-rose-800">{error}</p>}
    {!loading && !loadError && draft && <>
      {!canEditSettings && <p className="rounded-lg border border-slate-200 p-3 text-sm text-slate-600">{t('settingsReadOnly')}</p>}
      <form onSubmit={submitSettings} className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm sm:p-7">
        <CardTitle icon="school">{t('schoolProfile')}</CardTitle>
        <div className="mt-5 grid grid-cols-1 gap-5 sm:grid-cols-2">
          <FormField label={t('schoolNameEN')}><input className={inputClass} required maxLength={120} value={draft.name_en} disabled={!canEditSettings} onChange={(event) => setField('name_en', event.target.value)} /></FormField>
          <FormField label={t('schoolNameBN')}><input className={inputClass} required maxLength={120} value={draft.name_bn} disabled={!canEditSettings} onChange={(event) => setField('name_bn', event.target.value)} /></FormField>
          <FormField label={t('p3TaglineEN')}><input className={inputClass} maxLength={160} value={draft.tagline_en ?? ''} disabled={!canEditSettings} onChange={(event) => setField('tagline_en', event.target.value)} /></FormField>
          <FormField label={t('p3TaglineBN')}><input className={inputClass} maxLength={160} lang="bn" value={draft.tagline_bn ?? ''} disabled={!canEditSettings} onChange={(event) => setField('tagline_bn', event.target.value)} /></FormField>
          <LogoField value={draft.logo_url} disabled={!canEditSettings} inputClass={inputClass} authorized={authorized} onChange={url => setField('logo_url', url)} />
          <FormField label={t('schoolAddress')}><input className={inputClass} maxLength={500} value={draft.address} disabled={!canEditSettings} onChange={(event) => setField('address', event.target.value)} /></FormField>
          <FormField label={t('schoolPhone')}><input className={inputClass} type="tel" maxLength={32} value={draft.phone} disabled={!canEditSettings} onChange={(event) => setField('phone', event.target.value)} /></FormField>
          <FormField label={t('schoolEmail')}><input className={inputClass} type="email" maxLength={254} value={draft.email} disabled={!canEditSettings} onChange={(event) => setField('email', event.target.value)} /></FormField>
          <FormField label={t('preferredLanguage')}><select className={inputClass} value={draft.preferred_language} disabled={!canEditSettings} onChange={(event) => setField('preferred_language', event.target.value as 'en' | 'bn')}><option value="en">{t('languageEnglish')}</option><option value="bn">{t('languageBangla')}</option></select></FormField>
          <FormField label={t('dashboardTheme')}><select className={inputClass} value={draft.dashboard_theme} disabled={!canEditSettings} onChange={(event) => setField('dashboard_theme', event.target.value as 'light' | 'dark')}><option value="light">{t('lightTheme')}</option><option value="dark">{t('darkTheme')}</option></select></FormField>
          <FormField label={t('primaryColor')}><input className={inputClass} type="text" pattern="#[0-9a-fA-F]{6}" maxLength={7} value={draft.primary_color} disabled={!canEditSettings} onChange={(event) => setField('primary_color', event.target.value)} /></FormField>
          <FormField label={t('secondaryColor')}><input className={inputClass} type="text" pattern="#[0-9a-fA-F]{6}" maxLength={7} value={draft.secondary_color} disabled={!canEditSettings} onChange={(event) => setField('secondary_color', event.target.value)} /></FormField>
        </div>
        <fieldset className="mt-6 rounded-xl border border-slate-200 p-4 sm:p-5" aria-describedby="off-days-hint">
          <legend className="px-1 text-base font-semibold text-slate-900">{t('afOffDaysTitle')}</legend>
          <p id="off-days-hint" className="text-sm text-slate-600">{t('afOffDaysHint')}</p>
          <div className="mt-3 flex flex-wrap gap-2">{[6, 0, 1, 2, 3, 4, 5].map(day => {
            const checked = (draft.weekly_off_days ?? []).includes(day)
            return <label key={day} className={`flex min-h-11 cursor-pointer items-center gap-2 rounded-xl border px-3 text-sm font-semibold ${checked ? 'border-[var(--brand-primary)] bg-[var(--brand-soft)] text-slate-900' : 'border-slate-300 bg-white text-slate-700'} ${canEditSettings ? '' : 'cursor-default opacity-80'}`}>
              <input type="checkbox" className="h-4 w-4 accent-[var(--brand-primary)]" checked={checked} disabled={!canEditSettings}
                onChange={() => setField('weekly_off_days', checked ? (draft.weekly_off_days ?? []).filter(d => d !== day) : [...(draft.weekly_off_days ?? []), day].sort((a, b) => a - b))} />{t(`afWeekday_${day}`)}</label>
          })}</div>
          {(draft.weekly_off_days ?? []).length > 6 && <p role="alert" className="mt-2 text-sm text-rose-700">{t('afOffDaysTooMany')}</p>}
        </fieldset>
        <fieldset className="mt-6 rounded-xl border border-slate-200 p-4 sm:p-5">
          <legend className="px-1 text-base font-semibold text-slate-900">{t('uxPhotoSettingTitle')}</legend>
          <label className="flex items-start gap-3 text-sm text-slate-800">
            <input type="checkbox" className="mt-0.5 h-4 w-4 accent-[var(--brand-primary)]" checked={draft.student_photo_uploads ?? true} disabled={!canEditSettings} onChange={e => setField('student_photo_uploads', e.target.checked)} data-photo-setting />
            <span><span className="font-semibold">{t('uxPhotoSetting')}</span><span className="mt-0.5 block text-slate-600">{t('uxPhotoSettingHint')}</span></span>
          </label>
          <label className="mt-4 flex items-start gap-3 text-sm text-slate-800">
            <input type="checkbox" className="mt-0.5 h-4 w-4 accent-[var(--brand-primary)]" checked={draft.staff_photo_approval ?? false} disabled={!canEditSettings} onChange={e => setField('staff_photo_approval', e.target.checked)} data-staff-photo-setting />
            <span><span className="font-semibold">{t('stSettingApproval')}</span><span className="mt-0.5 block text-slate-600">{t('stSettingApprovalHelp')}</span></span>
          </label>
        </fieldset>
        <fieldset className="mt-6 rounded-xl border border-slate-200 p-4 sm:p-5" aria-describedby="transcript-hint">
          <legend className="px-1 text-base font-semibold text-slate-900">{t('transcriptSettingsTitle')}</legend>
          <p id="transcript-hint" className="text-sm text-slate-600">{t('transcriptSettingsHint')}</p>
          <div className="mt-3 flex flex-wrap gap-4">
            <label className="flex min-h-11 items-center gap-2 text-sm font-semibold text-slate-800"><input type="checkbox" className="h-4 w-4 accent-[var(--brand-primary)]" checked={draft.transcript_border} disabled={!canEditSettings} onChange={(event) => setField('transcript_border', event.target.checked)} />{t('transcriptBorderLabel')}</label>
            <label className="flex min-h-11 items-center gap-2 text-sm font-semibold text-slate-800"><input type="checkbox" className="h-4 w-4 accent-[var(--brand-primary)]" checked={draft.transcript_watermark} disabled={!canEditSettings} onChange={(event) => setField('transcript_watermark', event.target.checked)} />{t('transcriptWatermarkLabel')}</label>
          </div>
        </fieldset>
        <div className="mt-6 rounded-xl border border-slate-200 p-5" data-theme-preview={draft.dashboard_theme} style={previewStyle}>
          <h3 className="text-lg font-semibold">{t('preview')}</h3>
          <div className="mt-3 flex flex-wrap items-center gap-4">
            {previewLogo ? <img src={draft.logo_url} alt="" referrerPolicy="no-referrer" className="h-14 w-14 rounded-lg object-contain" /> : <span className="text-sm opacity-70">{t('noLogo')}</span>}
            <span className="font-bold">{i18n.language === 'bn' ? draft.name_bn : draft.name_en}</span>
          </div>
          <p className="mt-3 text-sm">{t('previewText')}</p>
          <span className="brand-button mt-3 inline-block rounded-lg px-4 py-2 text-sm font-semibold">{t('previewAction')}</span>
        </div>
        {canEditSettings && <div className="mt-6 flex flex-wrap gap-3"><button className={ui.primary} type="submit" disabled={saveSettings.isPending}>{saveSettings.isPending ? t('saving') : t('saveProfile')}</button><button type="button" className={ui.secondary} onClick={resetDrafts}>{t('discardChanges')}</button></div>}
      </form>
      {canEditSettings && <LandingPhotos authorized={authorized} />}
      {canEditSettings && <PublicPageEditor authorized={authorized} />}
      {canReadGrading && bands && <form onSubmit={submitGrading} className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm sm:p-7">
        <CardTitle icon="grade">{t('gradingScheme')}</CardTitle>
        <div className="mt-5 overflow-x-auto"><table className="ds-cards w-full min-w-[18rem] text-left text-sm"><thead><tr className="border-b border-slate-200"><th className="px-3 py-2.5">{t('grade')}</th><th className="px-3 py-2.5">{t('minMarks')}</th><th className="px-3 py-2.5">{t('maxMarks')}</th><th className="px-3 py-2.5">{t('gpa')}</th></tr></thead><tbody>{bands.map((band, index) => <tr key={index} className="border-b border-slate-100">
          {(['grade', 'min_marks', 'max_marks', 'gpa'] as const).map((field) => <td className="px-3 py-2.5" key={field}><input aria-label={`${t(field === 'min_marks' ? 'minMarks' : field === 'max_marks' ? 'maxMarks' : field)} ${band.grade}`} className={`${inputClass} min-w-0 px-2`} type={field === 'grade' ? 'text' : 'number'} min={field === 'gpa' ? 0 : field === 'grade' ? undefined : 0} max={field === 'gpa' ? 5 : field === 'grade' ? undefined : 100} step={field === 'gpa' ? '0.01' : '1'} required disabled={!canEditGrading} value={band[field]} onChange={(event) => setBands((current) => current?.map((row, rowIndex) => rowIndex === index ? { ...row, [field]: field === 'grade' ? event.target.value : Number(event.target.value) } : row) ?? null)} /></td>)}
        </tr>)}</tbody></table></div>
        {canEditGrading && <div className="mt-5 flex flex-wrap gap-3"><button type="submit" disabled={saveGrading.isPending} className={ui.primary}>{saveGrading.isPending ? t('saving') : t('saveGrading')}</button><button type="button" onClick={resetDrafts} className={ui.secondary}>{t('discardChanges')}</button></div>}
      </form>}
      {canReadModules && modules.data && <section className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm sm:p-7">
        <CardTitle icon="layers">{t('schoolModules')}</CardTitle><p className="mt-2 text-sm text-slate-600">{t('m10SettingsModulesMoved')}</p>
        <ul className="mt-4 flex flex-wrap gap-2">{modules.data.items.map((module) => <li key={module.key} className={`rounded-full px-3 py-1 text-sm font-medium ${module.enabled ? 'bg-emerald-50 text-emerald-800' : 'bg-slate-100 text-slate-600'}`}>{t(`m10Module_${module.key}`, { defaultValue: module.name })} · {module.enabled ? t('enabled') : t('disabled')}</li>)}</ul>
        <Link to="/admin/modules" className={`${ui.primary} mt-5`}>{t('m10OpenModules')}</Link>
      </section>}
    </>}
  </section>
}
