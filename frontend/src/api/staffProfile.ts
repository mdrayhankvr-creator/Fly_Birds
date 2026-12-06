import { bearerBlob, bearerRequest, json, type Employee, type EmployeeLeave } from './client'

// Staff profiles (checkpoint 4). The server leaves out every field the
// viewer may not see, so an absent field means "not for you".
export type Audience = { staff: boolean; families: boolean }
export type StaffVisibility = { phone: Audience; email: Audience; qualifications: Audience }
export type StaffCounts = { present: number; absent: number; leave: number }
export type StaffProfile = {
  id: string; kind: 'teacher' | 'non_teaching'; name_en: string; name_bn: string; designation: string; is_active: boolean; photo_version: string; signature_version?: string; employee_code?: string
  teaching: { subject_en: string; subject_bn: string; class_name: string; sections?: string }[]
  today: { start_minute: number; end_minute: number; subject_en: string; subject_bn: string; class_name: string; section_name: string; room: string }[]
  phone?: string; email?: string; qualifications?: string[]; joined_on?: string; mpo_index?: string; nid_masked?: string
  attendance?: { month: StaffCounts; session: StaffCounts }; leaves?: EmployeeLeave[]; visibility?: StaffVisibility
  // The sign-in number, for administrators only.
  user_id?: string; login_phone?: string; linked_account_email?: string; linked_account_role?: string
  self: boolean; can_edit_own: boolean; can_edit_official: boolean; can_reveal_nid: boolean; can_see_salary: boolean
  // What a photo that had to wait is doing, for the employee and for a
  // reviewer: pending, approved or rejected with the reason. photo_needs_
  // approval says this school asks for approval at all.
  photo_status?: '' | 'pending' | 'approved' | 'rejected'; photo_reason?: string; photo_needs_approval?: boolean
}
export type StaffPhotoState = { employee_id: string; needs_approval: boolean; status: '' | 'pending' | 'approved' | 'rejected'; reason: string; submitted_at: string | null; reviewed_at: string | null; has_photo: boolean }
export type StaffPhotoReview = { employee_id: string; name_en: string; name_bn: string; designation: string; kind: 'teacher' | 'non_teaching'; submitted_at: string; has_photo: boolean }
export type OwnProfileInput = { qualifications: string[]; visibility: StaffVisibility }
export type OfficialInput = { email?: string; mpo_index?: string; nid?: string }
export type CreateStaffWithLoginInput = { employee_code: string; confirm_employee_code: string; role: 'teacher' | 'head_teacher'; email: string; name_en: string; name_bn: string; designation: string; joined_on: string; qualifications: string[]; assignment?: { session_id: string; class_id: string; subject_id: string } }
export type CreatedStaffWithLogin = { employee: Employee; email: string; role: 'teacher' | 'head_teacher'; initial_password: string; expires_at: string }

const base = (id: string) => `/staff/profiles/${encodeURIComponent(id)}`
export const getStaffProfile = (token: string, id: string) => bearerRequest<StaffProfile>(id === 'me' ? '/staff/me/profile' : base(id), token)
export const linkStaffAccount = (token: string, id: string, input: { user_id: string; confirm_email: string; confirm_employee_code: string }) => bearerRequest(`/staff/employees/${encodeURIComponent(id)}/account-link`, token, json('POST', input))
export const createStaffWithLogin = (token: string, input: CreateStaffWithLoginInput, photo?: File) => {
  const body = new FormData()
  body.set('profile', JSON.stringify(input))
  if (photo) body.set('photo', photo)
  return bearerRequest<CreatedStaffWithLogin>('/staff/employees/with-login', token, { method: 'POST', body })
}
export const getStaffPhoto = (token: string, id: string, version: string) => bearerBlob(`${base(id)}/photo?v=${encodeURIComponent(version)}`, token)
export const saveOwnStaffProfile = (token: string, input: OwnProfileInput) => bearerRequest<StaffProfile>('/staff/me/profile', token, json('PATCH', input))
export const saveStaffOfficial = (token: string, id: string, input: OfficialInput) => bearerRequest<StaffProfile>(`/staff/employees/${encodeURIComponent(id)}/official`, token, json('PATCH', input))
export const removeStaffNID = (token: string, id: string) => bearerRequest<StaffProfile>(`/staff/employees/${encodeURIComponent(id)}/nid`, token, { method: 'DELETE' })
export const revealStaffNID = (token: string, id: string) => bearerRequest<{ nid: string }>(`${base(id)}/nid-reveal`, token, { method: 'POST' })
// The employee's own photo goes to /staff/me/photo; an administrator's change to the employee's record.
// A Blob arrives from the cropper, a File from a plain file input; both carry their own type.
export const saveStaffPhoto = (token: string, file: Blob, id?: string) => bearerRequest<StaffProfile>(id ? `/staff/employees/${encodeURIComponent(id)}/photo` : '/staff/me/photo', token, { method: 'PUT', headers: { 'Content-Type': file.type }, body: file })
export const deleteStaffPhoto = (token: string, id?: string) => bearerRequest<{ deleted: boolean }>(id ? `/staff/employees/${encodeURIComponent(id)}/photo` : '/staff/me/photo', token, { method: 'DELETE' })

// Staff photos waiting for approval (migration 1766): the employee's own, and
// the head teacher's or administrator's queue.
export const getOwnStaffPhotoState = (token: string) => bearerRequest<StaffPhotoState>('/staff/me/photo-state', token)
export const getOwnStaffPhotoWaiting = (token: string) => bearerBlob('/staff/me/photo-submission/image', token)
export const getStaffPhotoReviews = (token: string) => bearerRequest<{ items: StaffPhotoReview[]; total: number }>('/staff/photo-reviews', token)
export const getStaffPhotoReviewImage = (token: string, id: string) => bearerBlob(`/staff/photo-reviews/${encodeURIComponent(id)}/image`, token)
export const approveStaffPhoto = (token: string, id: string) => bearerRequest<{ status: string }>(`/staff/photo-reviews/${encodeURIComponent(id)}/approve`, token, { method: 'POST' })
export const rejectStaffPhoto = (token: string, id: string, reason: string) => bearerRequest<{ status: string }>(`/staff/photo-reviews/${encodeURIComponent(id)}/reject`, token, json('POST', { reason }))
