package httpapi

import (
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/documents"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/academic"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/academicsessions"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/analytics"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/attendance"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/audit"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/auth"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/classteacher"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/dashboard"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/exams"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/fees"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/people"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/promotion"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/rbac"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/routine"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/school"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/staff"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/users"
)

func NewRouter() *gin.Engine {
	return NewRouterWithAuth(nil, true)
}

func NewRouterWithAuth(service *auth.Service, secureCookies bool, authorization ...*rbac.Service) *gin.Engine {
	return NewRouterWithServices(service, secureCookies, firstRBAC(authorization), nil)
}

func firstRBAC(services []*rbac.Service) *rbac.Service {
	if len(services) > 0 {
		return services[0]
	}
	return nil
}

func NewRouterWithServices(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service) *gin.Engine {
	return NewRouterWithAll(service, secureCookies, grants, schoolService, nil, nil, nil)
}

func NewRouterWithAll(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionServices ...*academicsessions.Service) *gin.Engine {
	var sessionService *academicsessions.Service
	if len(sessionServices) > 0 {
		sessionService = sessionServices[0]
	}
	return NewRouterWithAcademicServices(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, nil)
}

func NewRouterWithAcademicServices(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, extraServices ...any) *gin.Engine {
	var sectionService *academic.SectionService
	var staffService *staff.Service
	for _, extra := range extraServices {
		switch typed := extra.(type) {
		case *academic.SectionService:
			sectionService = typed
		case *staff.Service:
			staffService = typed
		}
	}
	return NewRouterWithIntegratedServices(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, nil, staffService)
}

func NewRouterWithPeople(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service) *gin.Engine {
	return NewRouterWithIntegratedServices(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, nil)
}

func NewRouterWithBatchServices(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, staffService *staff.Service, attendanceService *attendance.Service) *gin.Engine {
	return NewRouterWithIntegratedServices(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, nil, nil, staffService, attendanceService)
}

func NewRouterWithIntegratedServices(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceServices ...*attendance.Service) *gin.Engine {
	var attendanceService *attendance.Service
	if len(attendanceServices) > 0 {
		attendanceService = attendanceServices[0]
	}
	return NewRouterWithStudentAttendance(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, nil)
}

func NewRouterWithStudentAttendance(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService) *gin.Engine {
	return NewRouterWithRoutine(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, studentAttendanceService, nil)
}

func NewRouterWithRoutine(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService, routineService *routine.Service) *gin.Engine {
	return NewRouterWithExams(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, studentAttendanceService, routineService, nil)
}

func NewRouterWithExams(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService, routineService *routine.Service, examService *exams.Service) *gin.Engine {
	return NewRouterWithFees(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, studentAttendanceService, routineService, examService, nil)
}

func NewRouterWithFees(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService, routineService *routine.Service, examService *exams.Service, feeService *fees.Service) *gin.Engine {
	return NewRouterWithCommunication(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, studentAttendanceService, routineService, examService, feeService, nil)
}

// NewRouterWithCommunication adds the M9 notices, events, notifications and
// class diary routes; a nil Communication answers them with 503.
func NewRouterWithCommunication(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService, routineService *routine.Service, examService *exams.Service, feeService *fees.Service, comm *Communication) *gin.Engine {
	return NewRouterWithAdmin(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, studentAttendanceService, routineService, examService, feeService, comm, nil)
}

// NewRouterWithAdmin adds the M10 control-center routes (overview, exports and
// backups); nil AdminServices answers them with 503.
func NewRouterWithAdmin(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService, routineService *routine.Service, examService *exams.Service, feeService *fees.Service, comm *Communication, adminServices *AdminServices) *gin.Engine {
	return NewRouterWithAnalytics(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, studentAttendanceService, routineService, examService, feeService, comm, adminServices, nil)
}

// NewRouterWithAnalytics adds the M11 analytics and report routes; a nil
// analytics service answers them with 503.
func NewRouterWithAnalytics(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService, routineService *routine.Service, examService *exams.Service, feeService *fees.Service, comm *Communication, adminServices *AdminServices, analyticsService *analytics.Service) *gin.Engine {
	return NewRouterWithPromotion(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, studentAttendanceService, routineService, examService, feeService, comm, adminServices, analyticsService, nil)
}

// NewRouterWithPromotion adds the M15 year-end promotion routes; a nil
// promotion service answers them with 503.
func NewRouterWithPromotion(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService, routineService *routine.Service, examService *exams.Service, feeService *fees.Service, comm *Communication, adminServices *AdminServices, analyticsService *analytics.Service, promotionService *promotion.Service) *gin.Engine {
	return NewRouterWithDocuments(service, secureCookies, grants, schoolService, userService, auditService, dashboardService, sessionService, academicService, sectionService, peopleService, staffService, attendanceService, studentAttendanceService, routineService, examService, feeService, comm, adminServices, analyticsService, promotionService, nil)
}

// NewRouterWithDocuments adds the E7 result document routes; a nil
// documents service answers them with 503. The class-teacher service
// (marksheet v2) is optional: without it those routes answer 503.
func NewRouterWithDocuments(service *auth.Service, secureCookies bool, grants *rbac.Service, schoolService *school.Service, userService *users.Service, auditService *audit.Service, dashboardService *dashboard.Service, sessionService *academicsessions.Service, academicService *academic.Service, sectionService *academic.SectionService, peopleService *people.Service, staffService *staff.Service, attendanceService *attendance.Service, studentAttendanceService *attendance.StudentService, routineService *routine.Service, examService *exams.Service, feeService *fees.Service, comm *Communication, adminServices *AdminServices, analyticsService *analytics.Service, promotionService *promotion.Service, documentService *documents.Service, classTeachers ...*classteacher.Service) *gin.Engine {
	router := gin.New()
	_ = router.SetTrustedProxies(nil)
	router.Use(gin.Logger(), requestLog(), gin.CustomRecovery(func(c *gin.Context, recovered any) {
		// requestLog, which wraps this, writes the line: it has the request
		// id and the route, and c.Error carries the panic to it.
		serverError(c, panicError(recovered))
		c.Abort()
	}), rejectNULQuery(), securityHeaders())
	router.HandleMethodNotAllowed = true
	moduleGuard := func(key string) gin.HandlerFunc {
		if schoolService == nil { // Compatibility for health-only and isolated legacy router tests.
			return func(c *gin.Context) { c.Next() }
		}
		return RequireModule(schoolService, key)
	}

	router.GET("/healthz", healthz)
	router.GET("/readyz", readyz)
	handler := &authHandler{service: service, secureCookies: secureCookies}
	authRoutes := router.Group("/auth")
	authRoutes.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	authRoutes.POST("/login", handler.login)
	authRoutes.POST("/refresh", handler.refresh)
	authRoutes.POST("/logout", handler.logout)
	// Demo quick login: 404 unless DEMO_QUICK_LOGIN=true; localhost only.
	authRoutes.GET("/demo-login", handler.demoLoginInfo)
	authRoutes.POST("/demo-login", handler.demoLogin)
	// "Forgot password" is public and answered only when a mail relay is
	// configured (SMTP_HOST); otherwise the GET reports it off and the page
	// keeps telling people to ask the school office. The limit on how often
	// one address may be asked for is in the database; the limit per client
	// is in the web container (nginx), which is where the real client
	// address is known.
	authRoutes.GET("/password/forgot", handler.forgotPasswordAvailable)
	authRoutes.POST("/password/forgot", handler.forgotPassword)
	authRoutes.GET("/password/reset", handler.resetPasswordTarget)
	authRoutes.POST("/password/reset", handler.resetPassword)
	// The recovery email on an account. Confirming one is public, because
	// the emailed link is opened wherever the mailbox is read and that is
	// usually not a signed-in browser; the single-use token is what stands
	// for the account there.
	authRoutes.GET("/recovery-email/verify", handler.recoveryEmailVerification)
	authRoutes.POST("/recovery-email/verify", handler.confirmRecoveryEmail)
	authRoutes.GET("/recovery-email", RequireAuth(service), RequirePermission(service, "auth:read_self"), moduleGuard("authentication"), handler.recoveryEmail)
	// Adding or changing the address needs the account's current password,
	// so it sits behind the same permission as changing the password: every
	// role that may change its own password may give its own address.
	authRoutes.POST("/recovery-email", RequireAuth(service), RequirePermission(service, "auth:password_change_self"), moduleGuard("authentication"), handler.setRecoveryEmail)
	authRoutes.POST("/recovery-email/code", RequireAuth(service), RequirePermission(service, "auth:password_change_self"), moduleGuard("authentication"), handler.confirmRecoveryEmailByCode)
	authRoutes.GET("/me", RequireAuth(service), RequirePermission(service, "auth:read_self"), moduleGuard("authentication"), handler.me)
	authRoutes.GET("/permissions", RequireAuth(service), RequirePermission(service, "auth:read_self"), moduleGuard("permissions"), handler.permissions)
	authRoutes.POST("/password", RequireAuth(service), RequirePermission(service, "auth:password_change_self"), moduleGuard("authentication"), handler.changePassword)
	authRoutes.GET("/siblings", RequireAuth(service), RequirePermission(service, "auth:read_self"), moduleGuard("authentication"), handler.siblings)
	authRoutes.POST("/switch", RequireAuth(service), RequirePermission(service, "auth:read_self"), moduleGuard("authentication"), handler.switchChild)
	rbacHandler := &rbacHandler{service: grants}
	management := router.Group("")
	management.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") }, RequireAuth(service), AuditDenied(auditService))
	management.GET("/roles", RequirePermission(service, "roles:read"), moduleGuard("permissions"), rbacHandler.roles)
	management.GET("/permissions", RequirePermission(service, "permissions:read"), moduleGuard("permissions"), rbacHandler.permissions)
	management.GET("/roles/:id/permissions", RequirePermission(service, "permissions:read"), moduleGuard("permissions"), rbacHandler.rolePermissions)
	management.GET("/roles/:id/permissions/history", RequirePermission(service, "permissions:read"), moduleGuard("permissions"), RequireAdministrator(), rbacHandler.history)
	management.GET("/permissions/matrix", RequirePermission(service, "permissions:read"), moduleGuard("permissions"), RequireAdministrator(), rbacHandler.matrix)
	management.PUT("/roles/:id/permissions", RequirePermission(service, "permissions:manage"), moduleGuard("permissions"), RequireAdministrator(), rbacHandler.setRolePermissions)
	management.GET("/users/:id/roles", RequirePermission(service, "roles:read"), moduleGuard("permissions"), rbacHandler.userRoles)
	management.PUT("/users/:id/roles", RequirePermission(service, "permissions:manage"), moduleGuard("permissions"), RequireAdministrator(), rbacHandler.setUserRoles)
	usersHandler := &usersHandler{service: userService}
	management.GET("/users", RequirePermission(service, "users:read"), moduleGuard("permissions"), RequireAdministrator(), usersHandler.list)
	management.POST("/users", RequirePermission(service, "users:create"), moduleGuard("permissions"), RequireAdministrator(), usersHandler.create)
	management.GET("/users/:id", RequirePermission(service, "users:read"), moduleGuard("permissions"), RequireAdministrator(), usersHandler.get)
	management.PATCH("/users/:id", RequirePermission(service, "users:update"), moduleGuard("permissions"), RequireAdministrator(), usersHandler.update)
	management.PATCH("/users/:id/status", RequirePermission(service, "users:update"), moduleGuard("permissions"), RequireAdministrator(), usersHandler.status)
	management.PATCH("/users/:id/login-phone", RequirePermission(service, "users:update"), moduleGuard("permissions"), RequireAdministrator(), usersHandler.loginPhone)
	management.POST("/users/:id/password-reset", RequirePermission(service, "users:update"), moduleGuard("permissions"), RequireAdministrator(), usersHandler.resetPassword)
	management.DELETE("/users/:id/recovery-email", RequirePermission(service, "users:update"), moduleGuard("permissions"), RequireAdministrator(), handler.clearUserRecoveryEmail)
	management.GET("/audit/actions", RequirePermission(service, "audit:read"), moduleGuard("permissions"), RequireAdministrator(), (&auditHandler{service: auditService}).actions)
	registerAdmin(management, service, adminServices, moduleGuard("permissions"))
	registerAnalytics(management, service, analyticsService, schoolService, moduleGuard)
	management.GET("/audit/events", RequirePermission(service, "audit:read"), moduleGuard("permissions"), RequireAdministrator(), (&auditHandler{service: auditService}).events)
	management.GET("/dashboard", RequirePermission(service, "auth:read_self"), moduleGuard("authentication"), (&dashboardHandler{service: dashboardService}).get)
	sessionsHandler := &academicSessionsHandler{service: sessionService}
	management.GET("/academic/sessions", RequirePermission(service, "academic_sessions:read"), moduleGuard("academics"), sessionsHandler.list)
	management.GET("/academic/sessions/current", RequirePermission(service, "academic_sessions:read"), moduleGuard("academics"), sessionsHandler.current)
	management.GET("/academic/sessions/:id", RequirePermission(service, "academic_sessions:read"), moduleGuard("academics"), sessionsHandler.get)
	management.POST("/academic/sessions", RequirePermission(service, "academic_sessions:create"), moduleGuard("academics"), RequireAdministrator(), sessionsHandler.create)
	management.PATCH("/academic/sessions/:id", RequirePermission(service, "academic_sessions:update"), moduleGuard("academics"), RequireAdministrator(), sessionsHandler.update)
	management.PATCH("/academic/sessions/:id/activation", RequirePermission(service, "academic_sessions:activate"), moduleGuard("academics"), RequireAdministrator(), sessionsHandler.activation)
	staffHandler := &staffHandler{service: staffService}
	management.GET("/staff/employees", RequirePermission(service, "staff:read"), moduleGuard("staff"), staffHandler.listEmployees)
	management.POST("/staff/employees", RequirePermission(service, "staff:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.saveEmployee)
	management.POST("/staff/employees/with-login", RequirePermission(service, "staff:manage"), RequirePermission(service, "users:create"), RequirePermission(service, "permissions:manage"), moduleGuard("staff"), moduleGuard("permissions"), RequireAdministrator(), staffHandler.createWithLogin)
	teacherSetup := &teacherSetupHandler{services: adminServices}
	management.GET("/staff/synthetic-setup/preview", RequirePermission(service, "staff:manage"), RequirePermission(service, "users:create"), RequirePermission(service, "permissions:manage"), moduleGuard("staff"), moduleGuard("permissions"), RequireAdministrator(), teacherSetup.preview)
	management.POST("/staff/synthetic-setup", RequirePermission(service, "staff:manage"), RequirePermission(service, "users:create"), RequirePermission(service, "permissions:manage"), moduleGuard("staff"), moduleGuard("permissions"), RequireAdministrator(), teacherSetup.apply)
	management.POST("/staff/employees/:id/account-link", RequirePermission(service, "staff:manage"), RequirePermission(service, "users:read"), moduleGuard("staff"), moduleGuard("permissions"), RequireAdministrator(), staffHandler.linkAccount)
	management.GET("/staff/me", RequirePermission(service, "staff:read_self"), moduleGuard("staff"), staffHandler.ownEmployee)
	management.GET("/staff/me/assignments", RequirePermission(service, "staff:read_self"), moduleGuard("staff"), staffHandler.ownAssignments)
	management.GET("/staff/me/profile", RequirePermission(service, "staff:read_self"), moduleGuard("staff"), staffHandler.ownProfile)
	management.GET("/staff/me/avatar", staffHandler.ownAvatar)
	management.PATCH("/staff/me/profile", RequirePermission(service, "staff:read_self"), moduleGuard("staff"), staffHandler.saveOwnProfile)
	management.PUT("/staff/me/photo", RequirePermission(service, "staff:read_self"), moduleGuard("staff"), staffHandler.savePhoto)
	management.DELETE("/staff/me/photo", RequirePermission(service, "staff:read_self"), moduleGuard("staff"), staffHandler.deletePhoto)
	registerStaffPhotos(management, service, moduleGuard("staff"), staffHandler)
	management.GET("/staff/profiles/:id", RequirePermission(service, "staff:profiles_read"), moduleGuard("staff"), staffHandler.profile)
	management.GET("/staff/profiles/:id/photo", RequirePermission(service, "staff:profiles_read"), moduleGuard("staff"), staffHandler.photo)
	management.POST("/staff/profiles/:id/nid-reveal", RequirePermission(service, "staff:profiles_read"), moduleGuard("staff"), staffHandler.revealNID)
	management.PATCH("/staff/employees/:id/official", RequirePermission(service, "staff:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.saveOfficial)
	management.DELETE("/staff/employees/:id/nid", RequirePermission(service, "staff:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.removeNID)
	management.PUT("/staff/employees/:id/photo", RequirePermission(service, "staff:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.savePhoto)
	management.DELETE("/staff/employees/:id/photo", RequirePermission(service, "staff:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.deletePhoto)
	management.GET("/staff/me/leaves", RequirePermission(service, "staff_leaves:request_self"), moduleGuard("staff"), staffHandler.ownLeaves)
	management.POST("/staff/me/leaves", RequirePermission(service, "staff_leaves:request_self"), moduleGuard("staff"), staffHandler.requestLeave)
	management.GET("/staff/employees/:id", RequirePermission(service, "staff:read"), moduleGuard("staff"), staffHandler.getEmployee)
	management.PATCH("/staff/employees/:id", RequirePermission(service, "staff:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.saveEmployee)
	management.GET("/staff/employees/:id/assignments", RequirePermission(service, "staff:read"), moduleGuard("staff"), staffHandler.listAssignments)
	management.POST("/staff/employees/:id/assignments", RequirePermission(service, "staff:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.addAssignment)
	management.DELETE("/staff/employees/:id/assignments/:assignmentId", RequirePermission(service, "staff:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.deleteAssignment)
	management.GET("/staff/employees/:id/leaves", RequirePermission(service, "staff_leaves:read"), moduleGuard("staff"), staffHandler.listLeaves)
	management.POST("/staff/employees/:id/leaves", RequirePermission(service, "staff_leaves:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.requestLeave)
	management.PATCH("/staff/leaves/:id/decision", RequirePermission(service, "staff_leaves:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.decideLeave)
	management.GET("/staff/employees/:id/salaries", RequirePermission(service, "staff_salary:read"), moduleGuard("staff"), RequireAdministrator(), staffHandler.listSalaries)
	management.POST("/staff/employees/:id/salaries", RequirePermission(service, "staff_salary:manage"), moduleGuard("staff"), RequireAdministrator(), staffHandler.addSalary)
	attendanceHandler := &attendanceHandler{service: attendanceService}
	management.GET("/attendance/sessions", RequirePermission(service, "attendance:teachers_read_self"), moduleGuard("attendance"), attendanceHandler.attendanceSessions)
	management.GET("/attendance/day", RequirePermission(service, "auth:read_self"), moduleGuard("attendance"), attendanceHandler.attendanceDay)
	management.GET("/attendance/teachers/roster", RequirePermission(service, "attendance:teachers_read"), moduleGuard("attendance"), attendanceHandler.teacherRoster)
	management.POST("/attendance/teachers", RequirePermission(service, "attendance:teachers_manage"), moduleGuard("attendance"), attendanceHandler.recordTeacher)
	management.PATCH("/attendance/teachers/:id", RequirePermission(service, "attendance:teachers_manage"), moduleGuard("attendance"), attendanceHandler.correctTeacher)
	management.GET("/attendance/teachers/me", RequirePermission(service, "attendance:teachers_read_self"), moduleGuard("attendance"), attendanceHandler.ownTeacherHistory)
	management.GET("/attendance/teachers/monthly", RequirePermission(service, "attendance:teachers_reports"), moduleGuard("attendance"), attendanceHandler.teacherMonthly)
	management.GET("/attendance/teachers/me/monthly", RequirePermission(service, "attendance:teachers_read_self"), moduleGuard("attendance"), attendanceHandler.ownTeacherMonthly)
	studentAttendance := &studentAttendanceHandler{service: studentAttendanceService}
	management.GET("/attendance/students/sections", RequirePermission(service, "attendance:students_read"), moduleGuard("attendance"), studentAttendance.sections)
	management.GET("/attendance/students/roster", RequirePermission(service, "attendance:students_read"), moduleGuard("attendance"), studentAttendance.roster)
	management.POST("/attendance/students", RequirePermission(service, "attendance:students_manage"), moduleGuard("attendance"), studentAttendance.record)
	management.PUT("/attendance/students/roster", RequirePermission(service, "attendance:students_manage"), moduleGuard("attendance"), studentAttendance.saveRoster)
	management.POST("/attendance/students/qr", RequirePermission(service, "attendance:students_manage"), moduleGuard("attendance"), studentAttendance.scan)
	management.PATCH("/attendance/students/:id", RequirePermission(service, "attendance:students_manage"), moduleGuard("attendance"), studentAttendance.correct)
	management.GET("/attendance/students/monthly", RequirePermission(service, "attendance:students_read"), moduleGuard("attendance"), studentAttendance.monthly)
	management.GET("/attendance/students/me/report", RequirePermission(service, "attendance:students_read_self"), moduleGuard("attendance"), studentAttendance.self)
	management.GET("/attendance/students/:id/report", RequirePermission(service, "attendance:students_read"), moduleGuard("attendance"), studentAttendance.staffReport)
	management.GET("/attendance/guardians/children/:id/report", RequirePermission(service, "attendance:guardians_read_children"), moduleGuard("attendance"), studentAttendance.child)
	management.GET("/attendance/alerts", RequirePermission(service, "attendance:alerts_read"), moduleGuard("attendance"), studentAttendance.alerts)
	tr := &routineHandler{service: routineService}
	management.POST("/routines/class-planner/preview", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.classPlannerPreview)
	management.GET("/routines/class-planner/draft", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.classPlannerDraft)
	management.PUT("/routines/class-planner/draft", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.classPlannerSave)
	management.POST("/routines/class-planner/publish", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.classPlannerPublish)
	management.GET("/routines/cohorts", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.cohortLessons)
	management.GET("/routines/cohorts/me", RequirePermission(service, "routine:read_self"), moduleGuard("routine"), RequireAnyRole("teacher", "student"), tr.cohortLessons)
	management.GET("/routines/cohorts/:id/roster", RequirePermission(service, "attendance:students_read"), moduleGuard("routine"), moduleGuard("attendance"), RequireAnyRole("admin", "teacher"), tr.cohortRoster)
	management.PUT("/routines/cohorts/:id/attendance", RequirePermission(service, "attendance:students_manage"), moduleGuard("routine"), moduleGuard("attendance"), RequireAnyRole("admin", "teacher"), tr.cohortAttendance)
	management.GET("/routines/classes", RequirePermission(service, "routine:read"), moduleGuard("routine"), tr.classes)
	management.POST("/routines/classes", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.createClass)
	management.GET("/routines/classes/me", RequirePermission(service, "routine:read_self"), moduleGuard("routine"), tr.ownClasses)
	management.GET("/routines/classes/children/:studentId", RequirePermission(service, "routine:read_children"), moduleGuard("routine"), tr.childClasses)
	management.PATCH("/routines/classes/:id", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.updateClass)
	management.DELETE("/routines/classes/:id", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.deleteClass)
	management.GET("/routines/exams", RequirePermission(service, "routine:read"), moduleGuard("routine"), tr.exams)
	management.POST("/routines/exams", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.createExam)
	management.GET("/routines/exams/me", RequirePermission(service, "routine:read_self"), moduleGuard("routine"), tr.ownExams)
	management.GET("/routines/exams/me/:id", RequirePermission(service, "routine:read_self"), moduleGuard("routine"), tr.ownExam)
	management.GET("/routines/exams/children/:studentId", RequirePermission(service, "routine:read_children"), moduleGuard("routine"), tr.childExams)
	management.GET("/routines/exams/children/:studentId/:id", RequirePermission(service, "routine:read_children"), moduleGuard("routine"), tr.childExam)
	management.GET("/routines/exams/:id", RequirePermission(service, "routine:read"), moduleGuard("routine"), tr.exam)
	management.PATCH("/routines/exams/:id", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.updateExam)
	management.DELETE("/routines/exams/:id", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.deleteExam)
	management.PATCH("/routines/exams/:id/publication", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.publication)
	management.POST("/routines/exams/:id/slots", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.createExamSlot)
	management.PATCH("/routines/exams/:id/slots/:slotId", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.updateExamSlot)
	management.DELETE("/routines/exams/:id/slots/:slotId", RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), tr.deleteExamSlot)
	// Term exam routine planner (E8).
	var termService *routine.TermService
	if routineService != nil {
		termService = routineService.Term
	}
	tp := &termRoutineHandler{service: termService}
	manage := func(h gin.HandlerFunc) []gin.HandlerFunc {
		return []gin.HandlerFunc{RequirePermission(service, "routine:manage"), moduleGuard("routine"), RequireAdministrator(), h}
	}
	read := func(h gin.HandlerFunc) []gin.HandlerFunc {
		return []gin.HandlerFunc{RequirePermission(service, "routine:read"), moduleGuard("routine"), h}
	}
	management.GET("/routines/rooms", read(tp.rooms)...)
	management.POST("/routines/rooms", manage(tp.saveRoom)...)
	management.PATCH("/routines/rooms/:id", manage(tp.saveRoom)...)
	management.GET("/routines/terms", read(tp.terms)...)
	management.GET("/routines/terms/me", RequirePermission(service, "routine:read_self"), moduleGuard("routine"), tp.mine)
	management.GET("/routines/terms/me/:versionId/pdf", RequirePermission(service, "routine:read_self"), moduleGuard("routine"), tp.minePDF)
	management.GET("/routines/duties/me", RequirePermission(service, "routine:read_self"), moduleGuard("routine"), tp.duties)
	management.POST("/routines/versions", manage(tp.createVersion)...)
	management.GET("/routines/versions/:id", read(tp.version)...)
	management.GET("/routines/versions/:id/pdf", read(tp.pdf)...)
	management.PATCH("/routines/versions/:id", manage(tp.updateVersion)...)
	management.DELETE("/routines/versions/:id", manage(tp.deleteVersion)...)
	management.POST("/routines/versions/:id/sittings", manage(tp.saveSitting)...)
	management.PATCH("/routines/versions/:id/sittings/:sittingId", manage(tp.saveSitting)...)
	management.DELETE("/routines/versions/:id/sittings/:sittingId", manage(tp.deleteSitting)...)
	management.POST("/routines/versions/:id/papers", manage(tp.addPaper)...)
	management.PATCH("/routines/versions/:id/papers/:paperId", manage(tp.placePaper)...)
	management.DELETE("/routines/versions/:id/papers/:paperId", manage(tp.deletePaper)...)
	management.POST("/routines/versions/:id/duties", manage(tp.addDuty)...)
	management.DELETE("/routines/versions/:id/duties/:dutyId", manage(tp.deleteDuty)...)
	management.POST("/routines/versions/:id/generate", manage(tp.generate)...)
	management.POST("/routines/versions/:id/submit", manage(tp.move("submitted"))...)
	management.POST("/routines/versions/:id/withdraw", manage(tp.move("draft"))...)
	management.POST("/routines/versions/:id/approve", RequirePermission(service, "routine:approve"), moduleGuard("routine"), tp.move("approved"))
	management.POST("/routines/versions/:id/return", RequirePermission(service, "routine:approve"), moduleGuard("routine"), tp.move("draft"))
	management.POST("/routines/versions/:id/publish", manage(tp.move("published"))...)
	management.POST("/routines/versions/:id/amend", manage(tp.amend)...)
	eh := &examHandler{service: examService}
	bh := &blueprintHandler{}
	if examService != nil {
		bh.service = examService.Blueprints()
	}
	management.GET("/exams/terms", RequirePermission(service, "exams:read"), moduleGuard("examinations"), bh.terms)
	management.POST("/exams/terms", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.saveTerm)
	management.PUT("/exams/terms/:id", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.saveTerm)
	management.DELETE("/exams/terms/:id", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.deleteTerm)
	management.GET("/exams/terms/:id/results", RequirePermission(service, "exams:read"), moduleGuard("examinations"), bh.termPreview)
	management.GET("/exams/terms/:id/setup", RequirePermission(service, "exams:read"), moduleGuard("examinations"), bh.setup)
	management.PUT("/exams/terms/:id/setup", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.saveSetup)
	management.POST("/exams/terms/:id/create", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.createTerm)
	management.GET("/exams/blueprints", RequirePermission(service, "exams:read"), moduleGuard("examinations"), bh.classBlueprints)
	management.POST("/exams/blueprints", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.createBlueprint)
	management.POST("/exams/blueprints/:id/versions", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.newVersion)
	management.GET("/exams/blueprint-versions/:id", RequirePermission(service, "exams:read"), moduleGuard("examinations"), bh.version)
	management.PUT("/exams/blueprint-versions/:id", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.saveDraft)
	management.DELETE("/exams/blueprint-versions/:id", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.deleteDraft)
	management.POST("/exams/blueprint-versions/:id/activate", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.activate)
	management.PUT("/exams/blueprint-versions/:id/visibility", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.visibility)
	management.POST("/exams/blueprint-versions/:id/sample", RequirePermission(service, "exams:read"), moduleGuard("examinations"), bh.sample)
	management.GET("/exams/subject-choices", RequirePermission(service, "exams:read"), moduleGuard("examinations"), bh.choices)
	management.PUT("/exams/subject-choices", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.saveChoices)
	management.PUT("/exams/fourth-subject-policy", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.saveFourthPolicy)
	// Religion Education choices are academic course decisions. Keep the
	// complete roster and choice data in Admin-only endpoints.
	management.GET("/exams/religion-choices", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.religionChoices)
	management.PUT("/exams/religion-options", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.saveReligionOptions)
	management.PUT("/exams/religion-choices", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.saveReligionChoices)
	management.POST("/exams/religion-choice-requests", RequireAnyPermission(service, "students:read_self", "guardians:read_children"), moduleGuard("examinations"), RequireAnyRole("student", "guardian"), bh.requestReligionCorrection)
	management.GET("/exams/religion-choice-options/:studentId", RequireAnyPermission(service, "students:read_self", "guardians:read_children"), moduleGuard("examinations"), RequireAnyRole("student", "guardian"), bh.religionCorrectionOptions)
	management.GET("/exams/religion-choice-requests", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.religionCorrectionRequests)
	management.POST("/exams/religion-choice-requests/:id/resolve", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), bh.resolveReligionCorrection)
	rh := &resultHandler{service: examService}
	// E6 result versions: staff read with exams:read; approval needs
	// exams:review (head teacher or administrator); publication and
	// corrections need exams:manage and an administrator.
	management.GET("/exams/results/overview", RequirePermission(service, "exams:read"), moduleGuard("examinations"), rh.overview)
	management.GET("/exams/results/review", RequirePermission(service, "exams:read"), moduleGuard("examinations"), rh.review)
	management.POST("/exams/results/approve", RequirePermission(service, "exams:review"), moduleGuard("examinations"), RequireAnyRole("admin", "head_teacher"), rh.approve)
	management.POST("/exams/results/publish", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), rh.publish)
	management.GET("/exams/results/history", RequirePermission(service, "exams:read"), moduleGuard("examinations"), rh.history)
	management.GET("/exams/results/versions/:versionId", RequirePermission(service, "exams:read"), moduleGuard("examinations"), rh.version)
	management.GET("/exams/me/term-results", RequirePermission(service, "exams:read_self"), moduleGuard("examinations"), rh.mine)
	management.GET("/exams/children/:studentId/term-results", RequirePermission(service, "exams:read_children"), moduleGuard("examinations"), rh.children)
	management.GET("/exams", RequirePermission(service, "exams:read"), moduleGuard("examinations"), eh.list)
	management.POST("/exams", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), eh.save)
	management.GET("/exams/assigned", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.assigned)
	management.GET("/exams/assigned/:id", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.assignedExam)
	management.GET("/exams/me/results", RequirePermission(service, "exams:read_self"), moduleGuard("examinations"), eh.cards)
	management.GET("/exams/me/results/:examId", RequirePermission(service, "exams:read_self"), moduleGuard("examinations"), eh.card)
	management.GET("/exams/children/:studentId/results", RequirePermission(service, "exams:read_children"), moduleGuard("examinations"), eh.childCards)
	management.GET("/exams/children/:studentId/results/:examId", RequirePermission(service, "exams:read_children"), moduleGuard("examinations"), eh.childCard)
	management.GET("/exams/:id", RequirePermission(service, "exams:read"), moduleGuard("examinations"), eh.get)
	management.PATCH("/exams/:id", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), eh.save)
	management.DELETE("/exams/:id", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), eh.delete)
	management.POST("/exams/:id/subjects", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), eh.subject)
	management.DELETE("/exams/:id/subjects/:subjectId", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), eh.deleteSubject)
	management.GET("/exams/:id/roster", RequirePermission(service, "exams:read"), moduleGuard("examinations"), eh.roster)
	management.GET("/exams/:id/assigned-roster", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.assignedRoster)
	management.PUT("/exams/:id/marks", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.marks)
	management.PATCH("/exams/:id/marks", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.patchMarks)
	management.GET("/exams/:id/sheets", RequirePermission(service, "exams:read"), moduleGuard("examinations"), eh.sheets)
	management.GET("/exams/assigned/:id/sheets", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.assignedSheets)
	management.GET("/exams/my-sheets", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.mySheets)
	management.GET("/exams/:id/sheets/:sheetId", RequirePermission(service, "exams:read"), moduleGuard("examinations"), eh.workspace("admin", false))
	management.GET("/exams/assigned/:id/sheets/:sheetId", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.workspace("teacher", false))
	management.GET("/exams/:id/sheets/:sheetId/history", RequirePermission(service, "exams:read"), moduleGuard("examinations"), eh.workspace("admin", true))
	management.GET("/exams/assigned/:id/sheets/:sheetId/history", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.workspace("teacher", true))
	management.POST("/exams/:id/sheets/:sheetId/submit", RequirePermission(service, "exams:enter_marks"), moduleGuard("examinations"), eh.sheetAction(exams.ActionSubmit))
	management.POST("/exams/:id/sheets/:sheetId/approve", RequirePermission(service, "exams:review"), moduleGuard("examinations"), RequireAnyRole("admin", "head_teacher"), eh.sheetAction(exams.ActionApprove))
	management.POST("/exams/:id/sheets/:sheetId/return", RequirePermission(service, "exams:review"), moduleGuard("examinations"), RequireAnyRole("admin", "head_teacher"), eh.sheetAction(exams.ActionReturn))
	management.PATCH("/exams/:id/state", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), eh.state)
	management.GET("/exams/:id/tabulation", RequirePermission(service, "exams:read"), moduleGuard("examinations"), eh.tabulation)
	management.GET("/exams/:id/results/:studentId", RequirePermission(service, "exams:read"), moduleGuard("examinations"), eh.adminCard)
	management.GET("/exams/:id/corrections", RequirePermission(service, "exams:read"), moduleGuard("examinations"), rh.corrections)
	management.POST("/exams/:id/corrections", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), rh.openCorrection)
	management.POST("/exams/:id/corrections/:correctionId/cancel", RequirePermission(service, "exams:manage"), moduleGuard("examinations"), RequireAdministrator(), rh.cancelCorrection)
	fh := &feeHandler{service: feeService}
	feeWriters := RequireAnyRole("admin", "accountant")
	management.GET("/fees/options", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.options)
	management.GET("/fees/students", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.students)
	management.GET("/fees/students/:id/statement", RequireAnyRole("admin", "head_teacher", "accountant"), RequireAnyPermission(service, "fees:read", "students:read"), moduleGuard("fees"), fh.statement)
	management.GET("/fees/categories", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.categories)
	management.POST("/fees/categories", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.saveCategory)
	management.PATCH("/fees/categories/:id", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.saveCategory)
	management.GET("/fees/structures", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.structures)
	management.POST("/fees/structures", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.saveStructure)
	management.PATCH("/fees/structures/:id", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.saveStructure)
	management.GET("/fees/concessions", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.concessions)
	management.GET("/fees/concessions/review", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.reviewConcessions)
	management.POST("/fees/concessions", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.saveConcession)
	management.DELETE("/fees/concessions/:id", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.deleteConcession)
	management.GET("/fees/dues", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.dues)
	management.POST("/fees/dues", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.assignDue)
	management.POST("/fees/dues/generate", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.generateDues)
	management.DELETE("/fees/dues/:id", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.deleteDue)
	management.GET("/fees/dues/:id/adjustments", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.adjustments)
	management.POST("/fees/dues/:id/adjustments", RequirePermission(service, "fees:manage"), moduleGuard("fees"), feeWriters, fh.adjust)
	management.GET("/fees/payments", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.payments)
	management.POST("/fees/payments", RequirePermission(service, "fees:collect"), moduleGuard("fees"), feeWriters, fh.recordPayment)
	management.GET("/fees/payments/:id", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.receipt)
	management.GET("/fees/reports/collections", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.collections)
	management.GET("/fees/reports/dues", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.dueReport)
	management.GET("/fees/me", RequirePermission(service, "fees:read_self"), moduleGuard("fees"), fh.ownStatement)
	management.GET("/fees/me/payments/:id", RequirePermission(service, "fees:read_self"), moduleGuard("fees"), fh.ownReceipt)
	management.GET("/fees/children/:studentId", RequirePermission(service, "fees:read_children"), moduleGuard("fees"), fh.childStatement)
	management.GET("/fees/children/:studentId/payments/:id", RequirePermission(service, "fees:read_children"), moduleGuard("fees"), fh.childReceipt)
	management.GET("/fees/online/status", RequirePermission(service, "auth:read_self"), moduleGuard("fees"), fh.onlineStatus)
	management.PUT("/fees/online/settings", RequirePermission(service, "fees:manage"), moduleGuard("fees"), RequireAdministrator(), fh.saveOnlineSettings)
	management.POST("/fees/payments/:id/void", RequirePermission(service, "fees:manage"), moduleGuard("fees"), RequireAdministrator(), fh.voidSimulatedPayment)
	management.POST("/fees/payments/:id/reverse", RequirePermission(service, "fees:manage"), moduleGuard("fees"), RequireAdministrator(), fh.reversePayment)
	management.GET("/fees/cancellations", RequirePermission(service, "fees:read"), moduleGuard("fees"), fh.cancellations)
	management.POST("/fees/cancellations/:id/revert", RequirePermission(service, "fees:manage"), moduleGuard("fees"), RequireAdministrator(), fh.revertCancellation)
	management.POST("/fees/online/intents", RequirePermission(service, "fees:pay_online"), moduleGuard("fees"), fh.startOnline)
	management.POST("/fees/online/intents/:id/confirm", RequirePermission(service, "fees:pay_online"), moduleGuard("fees"), fh.confirmOnline)
	management.GET("/accounts/entries", RequirePermission(service, "accounts:read"), moduleGuard("fees"), fh.entries)
	management.POST("/accounts/entries", RequirePermission(service, "accounts:manage"), moduleGuard("fees"), feeWriters, fh.saveEntry)
	management.DELETE("/accounts/entries/:id", RequirePermission(service, "accounts:manage"), moduleGuard("fees"), feeWriters, fh.deleteEntry)
	management.GET("/accounts/summary", RequirePermission(service, "accounts:read"), moduleGuard("fees"), fh.summary)
	registerCommunication(management, service, comm, moduleGuard)
	schoolHandler := &schoolHandler{service: schoolService}
	router.GET("/school/branding", schoolHandler.branding)
	// Public landing-page slideshow: photos the administrator chose to show.
	router.GET("/school/slides", schoolHandler.slides)
	router.GET("/school/slides/:id/image", schoolHandler.slideImage)
	// Public school page below the sign-in: only what the administrator wrote
	// for the public, never student records.
	router.GET("/school/public-page", schoolHandler.publicPage)
	router.GET("/school/public-page/head-photo", schoolHandler.headPhoto)
	router.GET("/school/logo", schoolHandler.logo)
	router.GET("/school/gallery/:id/image", schoolHandler.galleryImage)
	// Public card check: unauthenticated by design and reveals no personal data.
	router.GET("/public/id-cards/:token", verifyCard(&peopleHandler{service: peopleService}, schoolService))
	schoolRoutes := router.Group("/school")
	schoolRoutes.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") }, RequireAuth(service), AuditDenied(auditService))
	schoolRoutes.GET("/settings", RequirePermission(service, "school_settings:read"), RequireModule(schoolService, "school_settings"), schoolHandler.settings)
	schoolRoutes.PUT("/settings", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.saveSettings)
	schoolRoutes.POST("/slides", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.addSlide)
	schoolRoutes.PUT("/slides/order", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.reorderSlides)
	schoolRoutes.PATCH("/slides/:id", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.updateSlide)
	schoolRoutes.DELETE("/slides/:id", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.deleteSlide)
	schoolRoutes.GET("/public-page/edit", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.publicPageForEdit)
	schoolRoutes.PUT("/public-page", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.savePublicPage)
	schoolRoutes.PUT("/public-page/head-photo", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.saveHeadPhoto)
	schoolRoutes.DELETE("/public-page/head-photo", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.deleteHeadPhoto)
	schoolRoutes.PUT("/logo", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.saveLogo)
	schoolRoutes.DELETE("/logo", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.deleteLogo)
	schoolRoutes.POST("/gallery", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.addGalleryPhoto)
	schoolRoutes.PATCH("/gallery/:id", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.updateGalleryPhoto)
	schoolRoutes.DELETE("/gallery/:id", RequirePermission(service, "school_settings:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.deleteGalleryPhoto)
	schoolRoutes.GET("/grading", RequirePermission(service, "grading:read"), RequireModule(schoolService, "school_settings"), schoolHandler.grading)
	schoolRoutes.PUT("/grading", RequirePermission(service, "grading:update"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.saveGrading)
	schoolRoutes.GET("/modules", RequirePermission(service, "modules:read"), RequireModule(schoolService, "school_settings"), schoolHandler.modules)
	schoolRoutes.PUT("/modules/:key", RequirePermission(service, "modules:manage"), RequireModule(schoolService, "school_settings"), RequireAdministrator(), schoolHandler.saveModule)
	academicHandler := &academicHandler{service: academicService}
	academicRoutes := router.Group("/academic")
	academicRoutes.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") }, RequireAuth(service))
	academicRoutes.GET("/classes", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), academicHandler.classes)
	academicRoutes.POST("/classes", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveClass)
	academicRoutes.GET("/classes/:id", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), academicHandler.class)
	academicRoutes.PATCH("/classes/:id", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveClass)
	academicRoutes.GET("/subjects", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), academicHandler.subjects)
	academicRoutes.POST("/subjects", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveSubject)
	academicRoutes.GET("/subjects/:id", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), academicHandler.subject)
	academicRoutes.PATCH("/subjects/:id", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveSubject)
	academicRoutes.GET("/groups", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), academicHandler.groups)
	academicRoutes.POST("/groups", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveGroup)
	academicRoutes.PATCH("/groups/:id", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveGroup)
	academicRoutes.GET("/shifts", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), academicHandler.shifts)
	academicRoutes.POST("/shifts", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveShift)
	academicRoutes.PATCH("/shifts/:id", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveShift)
	academicRoutes.GET("/classes/:id/groups", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), academicHandler.classGroups)
	academicRoutes.PUT("/classes/:id/groups/:groupId/subjects", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.saveGroupSubjects)
	academicRoutes.GET("/classes/:id/subjects", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), academicHandler.mappings)
	academicRoutes.POST("/classes/:id/subjects", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.createMapping)
	academicRoutes.PATCH("/classes/:id/subjects/:subjectId", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.updateMapping)
	academicRoutes.DELETE("/classes/:id/subjects/:subjectId", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), academicHandler.deleteMapping)
	sectionHandler := &sectionsHandler{service: sectionService}
	academicRoutes.GET("/sections", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), sectionHandler.list)
	academicRoutes.POST("/sections", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), sectionHandler.save)
	academicRoutes.GET("/sections/:id", RequirePermission(service, "academics:read"), RequireModule(schoolService, "academics"), sectionHandler.get)
	academicRoutes.PATCH("/sections/:id", RequirePermission(service, "academics:manage"), RequireModule(schoolService, "academics"), RequireAdministrator(), sectionHandler.save)
	registerPromotions(router, service, &promotionHandler{service: promotionService}, moduleGuard("students"))
	registerDocuments(router, service, schoolService, &documentHandler{service: documentService}, moduleGuard("examinations"))
	var ct *classteacher.Service
	if len(classTeachers) > 0 {
		ct = classTeachers[0]
	}
	var admitService *routine.AdmitService
	if routineService != nil {
		admitService = routineService.Admit
	}
	registerMarksheetAdmit(router, management, service, schoolService, moduleGuard, ct, staffHandler, admitService)
	peopleHandler := &peopleHandler{service: peopleService}
	studentRoutes := router.Group("/students")
	studentRoutes.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") }, RequireAuth(service), RequireModule(schoolService, "students"))
	studentRoutes.GET("", RequirePermission(service, "students:read"), peopleHandler.students)
	studentRoutes.POST("", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.saveStudent)
	studentRoutes.POST("/import", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.importStudents)
	studentRoutes.POST("/admission", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.admit)
	studentRoutes.GET("/admission/defaults", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.admissionDefaults)
	studentRoutes.GET("/bulk-admission/template", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.bulkTemplate)
	studentRoutes.POST("/bulk-admission/preview", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.previewBulk)
	studentRoutes.POST("/bulk-admission", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.admitBulk)
	setup := &studentSetupHandler{services: adminServices}
	studentRoutes.GET("/synthetic-setup/preview", RequirePermission(service, "students:manage"), RequirePermission(service, "users:create"), RequireAdministrator(), setup.preview)
	studentRoutes.POST("/synthetic-setup", RequirePermission(service, "students:manage"), RequirePermission(service, "users:create"), RequireAdministrator(), setup.apply)
	studentRoutes.POST("/logins", RequirePermission(service, "students:manage"), RequirePermission(service, "users:create"), RequireAdministrator(), peopleHandler.createSectionLogins)
	studentRoutes.GET("/me", RequirePermission(service, "students:read_self"), peopleHandler.myStudent)
	studentRoutes.GET("/me/guardians", RequirePermission(service, "students:read_self"), peopleHandler.myGuardians)
	registerStudentPhotos(studentRoutes, service, peopleHandler)
	studentRoutes.GET("/cards", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.sectionCards)
	studentRoutes.GET("/card-settings", RequirePermission(service, "students:read"), peopleHandler.cardSettings)
	studentRoutes.PUT("/card-settings", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.saveCardSettings)
	studentRoutes.GET("/card-settings/signature", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.signature)
	studentRoutes.PUT("/card-settings/signature", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.saveSignature)
	studentRoutes.DELETE("/card-settings/signature", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.deleteSignature)
	studentRoutes.GET("/:id", RequirePermission(service, "auth:read_self"), peopleHandler.student)
	studentRoutes.PATCH("/:id", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.saveStudent)
	studentRoutes.POST("/:id/login", RequirePermission(service, "students:manage"), RequirePermission(service, "users:create"), RequireAdministrator(), peopleHandler.createStudentLogin)
	studentRoutes.DELETE("/:id", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.deleteStudent)
	studentRoutes.GET("/:id/card", RequirePermission(service, "auth:read_self"), peopleHandler.card)
	studentRoutes.GET("/:id/enrolments", RequireAnyPermission(service, "students:history_read", "students:read_self", "guardians:read_children"), peopleHandler.enrolments)
	studentRoutes.POST("/:id/card/reissue", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.reissueCard)
	studentRoutes.GET("/:id/photo", RequirePermission(service, "auth:read_self"), peopleHandler.photo)
	studentRoutes.PUT("/:id/photo", RequirePermission(service, "students:manage"), RequireAdministrator(), peopleHandler.savePhoto)
	studentRoutes.GET("/:id/guardians", RequireAnyPermission(service, "guardians:read", "analytics:read_assigned"), peopleHandler.relationships)
	studentRoutes.PUT("/:id/guardians", RequirePermission(service, "guardians:manage"), RequireAdministrator(), peopleHandler.link)
	studentRoutes.DELETE("/:id/guardians/:guardianId", RequirePermission(service, "guardians:manage"), RequireAdministrator(), peopleHandler.unlink)
	guardianRoutes := router.Group("/guardians")
	guardianRoutes.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") }, RequireAuth(service), RequireModule(schoolService, "students"))
	guardianRoutes.GET("", RequirePermission(service, "guardians:read"), peopleHandler.guardians)
	guardianRoutes.POST("", RequirePermission(service, "guardians:manage"), RequireAdministrator(), peopleHandler.saveGuardian)
	guardianRoutes.GET("/matches", RequirePermission(service, "guardians:read"), peopleHandler.guardianMatches)
	guardianRoutes.GET("/me", RequirePermission(service, "guardians:read_children"), peopleHandler.myGuardian)
	guardianRoutes.GET("/me/children", RequirePermission(service, "guardians:read_children"), peopleHandler.children)
	guardianRoutes.GET("/me/children/:id", RequirePermission(service, "guardians:read_children"), peopleHandler.child)
	guardianRoutes.GET("/:id", RequirePermission(service, "guardians:read"), peopleHandler.guardian)
	guardianRoutes.GET("/:id/students", RequirePermission(service, "guardians:read"), peopleHandler.guardianStudents)
	guardianRoutes.PATCH("/:id", RequirePermission(service, "guardians:manage"), RequireAdministrator(), peopleHandler.saveGuardian)
	guardianRoutes.DELETE("/:id", RequirePermission(service, "guardians:manage"), RequireAdministrator(), peopleHandler.deleteGuardian)
	router.NoRoute(func(c *gin.Context) {
		failure(c, http.StatusNotFound, "not_found", "route not found")
	})
	router.NoMethod(func(c *gin.Context) {
		failure(c, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})

	return router
}
