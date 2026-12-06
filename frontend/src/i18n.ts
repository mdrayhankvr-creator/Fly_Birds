import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import { schoolTranslations } from './schoolTranslations'
import { checkpoint4Translations } from './checkpoint4Translations'
import { academicTranslations } from './academicTranslations'
import { academicSessionsTranslations } from './academicSessionsTranslations'
import { staffTranslations } from './staffTranslations'
import { attendanceTranslations } from './attendanceTranslations'
import { studentAttendanceTranslations } from './studentAttendanceTranslations'
import { sectionTranslations } from './sectionTranslations'
import { peopleTranslations } from './peopleTranslations'
import { routineTranslations } from './routineTranslations'
import { examTranslations } from './examTranslations'
import { marksTranslations } from './marksTranslations'
import { examSetupTranslations } from './examSetupTranslations'
import { resultTranslations } from './resultTranslations'
import { feeTranslations } from './feeTranslations'
import { commTranslations } from './commTranslations'
import { adminTranslations } from './adminTranslations'
import { analyticsTranslations } from './analyticsTranslations'
import { shellTranslations } from './shellTranslations'
import { uxTranslations } from './uxTranslations'
import { premiumUiTranslations } from './premiumUiTranslations'
import { landingTranslations } from './landingTranslations'
import { idCardTranslations } from './idCardTranslations'
import { premiumUi2Translations } from './premiumUi2Translations'
import { checkpoint3Translations } from './checkpoint3Translations'
import { promotionTranslations } from './promotionTranslations'
import { premiumUi4Translations } from './premiumUi4Translations'
import { premiumUi5Translations } from './premiumUi5Translations'
import { e7Translations } from './e7Translations'
import { auditFixesTranslations } from './auditFixesTranslations'
import { routinePlannerTranslations } from './routinePlannerTranslations'
import { religionCohortTranslations } from './religionCohortTranslations'
import { classRoutinePlannerTranslations } from './classRoutinePlannerTranslations'
import { marksheetAdmitTranslations } from './marksheetAdmitTranslations'
import { publicPolishTranslations } from './publicPolishTranslations'
import { publicFooterTranslations } from './publicFooterTranslations'
import { staffPhotoTranslations } from './staffPhotoTranslations'
import { uxRound2Translations } from './uxRound2Translations'
import { publicDesignTranslations } from './publicDesignTranslations'
import { diaryCommentTranslations } from './diaryCommentTranslations'
import { profileRedesignTranslations } from './profileRedesignTranslations'
import { passwordResetTranslations } from './passwordResetTranslations'
import { gmailRecoveryTranslations } from './gmailRecoveryTranslations'
import { studentSetupTranslations } from './studentSetupTranslations'
import { teacherSetupTranslations } from './teacherSetupTranslations'

const savedLanguage = localStorage.getItem('flybirds.language')
const language = savedLanguage === 'bn' ? 'bn' : 'en'
document.documentElement.lang = language

void i18n.use(initReactI18next).init({
  resources: {
    en: {
      translation: {
        appName: 'Fly_Birds',
        home: 'Home',
        language: 'Language',
        description: 'The M0 foundation is ready for school configuration and role-based features in later milestones.',
        apiStatus: 'API status',
        checking: 'Checking…',
        online: 'Online',
        offline: 'Unavailable',
        healthNote: 'This checks the backend health endpoint. Database readiness is not included.',
        reload: 'Check again',
        notFound: 'Page not found',
        backHome: 'Back to home',
        signIn: 'Sign in',
        signingIn: 'Signing in…',
        signOut: 'Sign out',
        account: 'Account',
        accountHeading: 'Your account',
        accountDescription: 'The details your school uses to identify you when you sign in.',
        loadingAccount: 'Loading your account…',
        accountError: 'Your account could not be loaded. Try again.',
        role: 'Role',
        email: 'Email address',
        password: 'Password',
        welcomeBack: 'Welcome back',
        loginDescription: 'Use the account issued by your school administrator.',
        invalidLoginForm: 'Enter a valid email and password of at most 72 bytes.',
        invalidCredentials: 'Invalid email or password.',
        authUnavailable: 'Sign-in is unavailable until the database is configured.',
        loginError: 'Sign-in failed. Please try again.',
        logoutError: 'Sign-out failed. Please try again.',
        sessionExpired: 'Your session expired. Please sign in again.',
        restoringSession: 'Restoring your session…',
        administration: 'Administration',
        permissionEditor: 'Permissions',
        permissionEditorDescription: 'Review and update the permissions assigned to each role. Changes take effect for active sessions immediately.',
        roles: 'Roles',
        permissionMatrix: 'Permission matrix',
        loadingPermissions: 'Loading permissions…',
        loadPermissionsError: 'Permissions could not be loaded.',
        permissionDenied: 'You do not have permission to view this page.',
        noRoles: 'No roles are available.',
        noPermissions: 'No permissions are available.',
        saveChanges: 'Save changes',
        saving: 'Saving…',
        permissionsSaved: 'Permissions saved.',
        savePermissionsError: 'Permissions could not be saved. Please try again.',
        lastAdminError: 'The last authorized administrator must remain.',
      },
    },
    bn: {
      translation: {
        appName: 'ফ্লাই বার্ডস',
        home: 'হোম',
        language: 'ভাষা',
        description: 'পরবর্তী ধাপে স্কুলের সেটিংস ও ভূমিকা অনুযায়ী সুবিধা যোগ করার জন্য M0 ভিত্তি প্রস্তুত।',
        apiStatus: 'এপিআই অবস্থা',
        checking: 'যাচাই করা হচ্ছে…',
        online: 'সচল',
        offline: 'পাওয়া যাচ্ছে না',
        healthNote: 'এটি ব্যাকএন্ডের স্বাস্থ্য পরীক্ষা করে। ডাটাবেসের প্রস্তুতি এতে অন্তর্ভুক্ত নয়।',
        reload: 'আবার পরীক্ষা করুন',
        notFound: 'পৃষ্ঠাটি পাওয়া যায়নি',
        backHome: 'হোমে ফিরুন',
        signIn: 'সাইন ইন',
        signingIn: 'সাইন ইন করা হচ্ছে…',
        signOut: 'সাইন আউট',
        account: 'অ্যাকাউন্ট',
        accountHeading: 'আপনার অ্যাকাউন্ট',
        accountDescription: 'সাইন ইন করার সময় বিদ্যালয় যে তথ্য দিয়ে আপনাকে চেনে।',
        loadingAccount: 'অ্যাকাউন্টের তথ্য আনা হচ্ছে…',
        accountError: 'অ্যাকাউন্টের তথ্য আনা যায়নি। আবার চেষ্টা করুন।',
        role: 'ভূমিকা',
        email: 'ইমেইল ঠিকানা',
        password: 'পাসওয়ার্ড',
        welcomeBack: 'আবার স্বাগতম',
        loginDescription: 'স্কুল প্রশাসকের দেওয়া অ্যাকাউন্ট ব্যবহার করুন।',
        invalidLoginForm: 'সঠিক ইমেইল এবং সর্বোচ্চ ৭২ বাইটের পাসওয়ার্ড লিখুন।',
        invalidCredentials: 'ইমেইল বা পাসওয়ার্ড সঠিক নয়।',
        authUnavailable: 'ডাটাবেস কনফিগার না হওয়া পর্যন্ত সাইন ইন করা যাবে না।',
        loginError: 'সাইন ইন ব্যর্থ হয়েছে। আবার চেষ্টা করুন।',
        logoutError: 'সাইন আউট ব্যর্থ হয়েছে। আবার চেষ্টা করুন।',
        sessionExpired: 'আপনার সেশনের মেয়াদ শেষ হয়েছে। আবার সাইন ইন করুন।',
        restoringSession: 'আপনার সেশন পুনরুদ্ধার করা হচ্ছে…',
        administration: 'প্রশাসন',
        permissionEditor: 'অনুমতি',
        permissionEditorDescription: 'প্রতিটি ভূমিকার অনুমতি দেখুন ও পরিবর্তন করুন। পরিবর্তন সক্রিয় সেশনেও সঙ্গে সঙ্গে কার্যকর হয়।',
        roles: 'ভূমিকা',
        permissionMatrix: 'অনুমতির তালিকা',
        loadingPermissions: 'অনুমতি আনা হচ্ছে…',
        loadPermissionsError: 'অনুমতি আনা যায়নি।',
        permissionDenied: 'এই পৃষ্ঠা দেখার অনুমতি আপনার নেই।',
        noRoles: 'কোনো ভূমিকা নেই।',
        noPermissions: 'কোনো অনুমতি নেই।',
        saveChanges: 'পরিবর্তন সংরক্ষণ করুন',
        saving: 'সংরক্ষণ করা হচ্ছে…',
        permissionsSaved: 'অনুমতি সংরক্ষণ করা হয়েছে।',
        savePermissionsError: 'অনুমতি সংরক্ষণ করা যায়নি। আবার চেষ্টা করুন।',
        lastAdminError: 'সর্বশেষ অনুমোদিত প্রশাসককে রাখতে হবে।',
      },
    },
  },
  lng: language,
  fallbackLng: 'en',
  interpolation: { escapeValue: false },
})

i18n.addResourceBundle('en', 'translation', schoolTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', schoolTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', checkpoint4Translations.en, true, true)
i18n.addResourceBundle('bn', 'translation', checkpoint4Translations.bn, true, true)
i18n.addResourceBundle('en', 'translation', academicTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', academicTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', academicSessionsTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', academicSessionsTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', staffTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', staffTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', attendanceTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', attendanceTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', studentAttendanceTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', studentAttendanceTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', sectionTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', sectionTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', peopleTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', peopleTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', routineTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', routineTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', examTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', examTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', marksTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', marksTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', examSetupTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', examSetupTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', resultTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', resultTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', feeTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', feeTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', commTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', commTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', adminTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', adminTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', analyticsTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', analyticsTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', shellTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', shellTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', uxTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', uxTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', premiumUiTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', premiumUiTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', landingTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', landingTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', idCardTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', idCardTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', premiumUi2Translations.en, true, true)
i18n.addResourceBundle('bn', 'translation', premiumUi2Translations.bn, true, true)
i18n.addResourceBundle('en', 'translation', checkpoint3Translations.en, true, true)
i18n.addResourceBundle('bn', 'translation', checkpoint3Translations.bn, true, true)
i18n.addResourceBundle('en', 'translation', promotionTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', promotionTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', premiumUi4Translations.en, true, true)
i18n.addResourceBundle('bn', 'translation', premiumUi4Translations.bn, true, true)
i18n.addResourceBundle('en', 'translation', premiumUi5Translations.en, true, true)
i18n.addResourceBundle('bn', 'translation', premiumUi5Translations.bn, true, true)
i18n.addResourceBundle('en', 'translation', e7Translations.en, true, true)
i18n.addResourceBundle('bn', 'translation', e7Translations.bn, true, true)
i18n.addResourceBundle('en', 'translation', auditFixesTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', auditFixesTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', routinePlannerTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', routinePlannerTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', religionCohortTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', religionCohortTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', classRoutinePlannerTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', classRoutinePlannerTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', marksheetAdmitTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', marksheetAdmitTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', publicPolishTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', publicPolishTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', publicFooterTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', publicFooterTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', uxRound2Translations.en, true, true)
i18n.addResourceBundle('bn', 'translation', uxRound2Translations.bn, true, true)
i18n.addResourceBundle('en', 'translation', staffPhotoTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', staffPhotoTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', publicDesignTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', publicDesignTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', diaryCommentTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', diaryCommentTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', profileRedesignTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', profileRedesignTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', passwordResetTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', passwordResetTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', gmailRecoveryTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', gmailRecoveryTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', studentSetupTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', studentSetupTranslations.bn, true, true)
i18n.addResourceBundle('en', 'translation', teacherSetupTranslations.en, true, true)
i18n.addResourceBundle('bn', 'translation', teacherSetupTranslations.bn, true, true)

export default i18n
