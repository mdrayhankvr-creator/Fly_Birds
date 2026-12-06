package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/auth"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/database"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/school"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/staff"
)

// TestPostgresStaffPhotoApproval walks the staff photo through both settings:
// with approval off the photo a member of staff sets for themselves is in use
// at once, with it on it waits for the head teacher, and in neither case may
// one teacher touch another's. It also checks that an administrator's change
// never waits and that removing a photo leaves nothing behind.
func TestPostgresStaffPhotoApproval(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AUTH_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var random [5]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(random[:])
	const password = "Staff-photo-password-2026"
	authService, err := auth.NewService(auth.NewRepository(db), bytes.Repeat([]byte{0x74}, 32))
	if err != nil {
		t.Fatal(err)
	}
	pattern := "%-photo-" + suffix + "@example.test"
	makeUser := func(label, role string) auth.User {
		t.Helper()
		u, e := authService.BootstrapUser(ctx, label+"-photo-"+suffix+"@example.test", password, role)
		if e != nil {
			t.Fatal(e)
		}
		return u
	}
	adminUser, head, owner, colleague := makeUser("admin", "admin"), makeUser("head", "head_teacher"), makeUser("owner", "teacher"), makeUser("colleague", "teacher")
	code := strings.ToUpper(suffix)
	var ownerEmployee, colleagueEmployee, headEmployee string
	employee := func(label, userID, letter string) string {
		t.Helper()
		var id string
		if err := db.Raw("INSERT INTO employees (employee_code,user_id,kind,name_en,name_bn,designation,joined_on) VALUES (?,?,'teacher',?,?,'Assistant Teacher','2021-01-01') RETURNING id",
			letter+code, userID, label, label).Scan(&id).Error; err != nil {
			t.Fatal(err)
		}
		return id
	}
	ownerEmployee = employee("Owner Teacher", owner.ID, "P")
	colleagueEmployee = employee("Colleague Teacher", colleague.ID, "Q")
	headEmployee = employee("Head Teacher", head.ID, "H")
	var approvalBefore bool
	db.Raw("SELECT staff_photo_approval FROM school_settings WHERE id = 1").Scan(&approvalBefore)
	var moduleBefore bool
	db.Table("school_modules").Select("enabled").Where("school_id=? AND module_key='staff'", school.SingleSchoolID).Scan(&moduleBefore)
	db.Table("school_modules").Where("school_id=? AND module_key='staff'", school.SingleSchoolID).Update("enabled", true)
	t.Cleanup(func() {
		db.Exec("UPDATE school_settings SET staff_photo_approval = ? WHERE id = 1", approvalBefore)
		db.Table("school_modules").Where("school_id=? AND module_key='staff'", school.SingleSchoolID).Update("enabled", moduleBefore)
		db.Exec("DELETE FROM employees WHERE id IN (?,?,?)", ownerEmployee, colleagueEmployee, headEmployee)
		db.Exec("DELETE FROM auth_sessions WHERE user_id IN (SELECT id FROM users WHERE email LIKE ?)", pattern)
		db.Exec("DELETE FROM users WHERE email LIKE ?", pattern)
	})

	staffService := staff.NewService(staff.NewRepository(db))
	staffService.Photos = staff.NewPhotoReviews(db)
	router := NewRouterWithBatchServices(authService, true, nil, school.NewService(school.NewRepository(db)), nil, nil, nil, nil, nil, staffService, nil)
	token := func(u auth.User) string {
		c, e := authService.Login(ctx, u.Email, password)
		if e != nil {
			t.Fatal(e)
		}
		return "Bearer " + c.AccessToken
	}
	as := map[string]string{"admin": token(adminUser), "head": token(head), "owner": token(owner), "colleague": token(colleague)}
	send := func(who, method, path, kind string, body []byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if kind != "" {
			req.Header.Set("Content-Type", kind)
		}
		if token := as[who]; token != "" {
			req.Header.Set("Authorization", token)
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s %s: got %d want %d: %s", who, method, path, res.Code, want, res.Body.String())
		}
		return res
	}
	call := func(who, method, path, body string, want int) []byte {
		t.Helper()
		kind := ""
		if body != "" {
			kind = "application/json"
		}
		return send(who, method, path, kind, []byte(body), want).Body.Bytes()
	}
	picture := func(shade uint8) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 320, 400))
		for y := 0; y < 400; y++ {
			for x := 0; x < 320; x++ {
				img.Set(x, y, color.RGBA{shade, uint8(x % 251), uint8(y % 239), 255})
			}
		}
		var b bytes.Buffer
		_ = png.Encode(&b, img)
		return b.Bytes()
	}
	profile := func(who, id string) staff.Profile {
		t.Helper()
		var body struct {
			Data staff.Profile `json:"data"`
		}
		if err := json.Unmarshal(call(who, "GET", "/staff/profiles/"+id, "", 200), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data
	}
	pending := func(who string, want int) []staff.PhotoReview {
		t.Helper()
		var body struct {
			Data struct {
				Items []staff.PhotoReview `json:"items"`
			} `json:"data"`
		}
		raw := call(who, "GET", "/staff/photo-reviews", "", 200)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		mine := []staff.PhotoReview{}
		for _, item := range body.Data.Items {
			if item.EmployeeID == ownerEmployee || item.EmployeeID == colleagueEmployee || item.EmployeeID == headEmployee {
				mine = append(mine, item)
			}
		}
		if len(mine) != want {
			t.Fatalf("%s sees %d of this test's photos waiting, want %d: %s", who, len(mine), want, raw)
		}
		return mine
	}

	// ---- approval off (the default): a teacher's own photo is in use at once.
	if approvalBefore {
		t.Fatalf("staff photo approval defaults to on; migration 1766 sets it off")
	}
	send("owner", http.MethodPut, "/staff/me/photo", "image/png", picture(10), 200)
	first := profile("owner", ownerEmployee)
	if first.PhotoVersion == "" || first.PhotoStatus != "" {
		t.Fatalf("own photo with approval off: version %q status %q", first.PhotoVersion, first.PhotoStatus)
	}
	send("owner", http.MethodGet, "/staff/profiles/"+ownerEmployee+"/photo", "", nil, 200)

	// Nobody else may set it, whatever the setting says.
	send("colleague", http.MethodPut, "/staff/employees/"+ownerEmployee+"/photo", "image/png", picture(20), 403)
	send("head", http.MethodPut, "/staff/employees/"+ownerEmployee+"/photo", "image/png", picture(20), 403)
	send("colleague", http.MethodDelete, "/staff/employees/"+ownerEmployee+"/photo", "", nil, 403)
	if again := profile("owner", ownerEmployee); again.PhotoVersion != first.PhotoVersion {
		t.Fatalf("a refused change altered the photo: %q then %q", first.PhotoVersion, again.PhotoVersion)
	}

	// ---- approval on: the same upload now waits, and the photo in use stays.
	db.Exec("UPDATE school_settings SET staff_photo_approval = true WHERE id = 1")
	send("owner", http.MethodPut, "/staff/me/photo", "image/png", picture(30), 200)
	waiting := profile("owner", ownerEmployee)
	if waiting.PhotoStatus != "pending" || waiting.PhotoVersion != first.PhotoVersion || !waiting.PhotoNeedsApproval {
		t.Fatalf("waiting photo: status %q version %q needs approval %v", waiting.PhotoStatus, waiting.PhotoVersion, waiting.PhotoNeedsApproval)
	}
	// The employee sees their own waiting photo; a colleague sees neither the
	// image nor the queue.
	send("owner", http.MethodGet, "/staff/me/photo-submission/image", "", nil, 200)
	send("colleague", http.MethodGet, "/staff/photo-reviews", "", nil, 403)
	send("colleague", http.MethodGet, "/staff/photo-reviews/"+ownerEmployee+"/image", "", nil, 403)
	send("colleague", http.MethodPost, "/staff/photo-reviews/"+ownerEmployee+"/approve", "", nil, 403)
	// A colleague opening the profile is not told a photo was sent.
	if seen := profile("colleague", ownerEmployee); seen.PhotoStatus != "" || seen.PhotoReason != "" {
		t.Fatalf("a colleague sees the waiting state: %q %q", seen.PhotoStatus, seen.PhotoReason)
	}

	// The head teacher turns it down with a reason, which the employee sees.
	if items := pending("head", 1); items[0].EmployeeID != ownerEmployee || !items[0].HasPhoto {
		t.Fatalf("queue holds %+v", items[0])
	}
	send("head", http.MethodGet, "/staff/photo-reviews/"+ownerEmployee+"/image", "", nil, 200)
	call("head", "POST", "/staff/photo-reviews/"+ownerEmployee+"/reject", `{"reason":"  "}`, 400)
	call("head", "POST", "/staff/photo-reviews/"+ownerEmployee+"/reject", `{"reason":"Please face the camera"}`, 200)
	turned := profile("owner", ownerEmployee)
	if turned.PhotoStatus != "rejected" || turned.PhotoReason != "Please face the camera" || turned.PhotoVersion != first.PhotoVersion {
		t.Fatalf("rejected photo: status %q reason %q version %q", turned.PhotoStatus, turned.PhotoReason, turned.PhotoVersion)
	}
	pending("head", 0)
	if body := call("head", "POST", "/staff/photo-reviews/"+ownerEmployee+"/approve", "", 409); !bytes.Contains(body, []byte("not_pending")) {
		t.Fatalf("approving nothing: %s", body)
	}

	// A second try is approved, and only then does the photo in use change.
	send("owner", http.MethodPut, "/staff/me/photo", "image/png", picture(40), 200)
	pending("head", 1)
	call("head", "POST", "/staff/photo-reviews/"+ownerEmployee+"/approve", "", 200)
	approved := profile("owner", ownerEmployee)
	if approved.PhotoStatus != "approved" || approved.PhotoVersion == "" || approved.PhotoVersion == first.PhotoVersion {
		t.Fatalf("approved photo: status %q version %q (was %q)", approved.PhotoStatus, approved.PhotoVersion, first.PhotoVersion)
	}
	send("owner", http.MethodGet, "/staff/me/photo-submission/image", "", nil, 404)
	var kept int64
	db.Raw("SELECT count(*) FROM employee_photo_submissions WHERE employee_id = ? AND content IS NOT NULL", ownerEmployee).Scan(&kept)
	if kept != 0 {
		t.Fatalf("an approved submission still holds the image")
	}

	// ---- the administrator never waits, and neither does a reviewer's own.
	send("admin", http.MethodPut, "/staff/employees/"+ownerEmployee+"/photo", "image/png", picture(50), 200)
	byOffice := profile("admin", ownerEmployee)
	if byOffice.PhotoVersion == approved.PhotoVersion || byOffice.PhotoStatus == "pending" {
		t.Fatalf("the office's change waited: version %q status %q", byOffice.PhotoVersion, byOffice.PhotoStatus)
	}
	send("head", http.MethodPut, "/staff/me/photo", "image/png", picture(60), 200)
	if own := profile("head", headEmployee); own.PhotoVersion == "" || own.PhotoStatus == "pending" {
		t.Fatalf("a reviewer's own photo waited: version %q status %q", own.PhotoVersion, own.PhotoStatus)
	}
	pending("admin", 0)

	// A photo waiting when the office sets one by hand is answered by it.
	send("owner", http.MethodPut, "/staff/me/photo", "image/png", picture(70), 200)
	pending("admin", 1)
	send("admin", http.MethodPut, "/staff/employees/"+ownerEmployee+"/photo", "image/png", picture(80), 200)
	pending("admin", 0)

	// ---- removing the photo: initials again, and nothing left to approve.
	send("owner", http.MethodPut, "/staff/me/photo", "image/png", picture(90), 200)
	pending("admin", 1)
	send("admin", http.MethodDelete, "/staff/employees/"+ownerEmployee+"/photo", "", nil, 200)
	gone := profile("admin", ownerEmployee)
	if gone.PhotoVersion != "" || gone.PhotoStatus == "pending" {
		t.Fatalf("after removal: version %q status %q", gone.PhotoVersion, gone.PhotoStatus)
	}
	send("admin", http.MethodGet, "/staff/profiles/"+ownerEmployee+"/photo", "", nil, 404)
	pending("admin", 0)

	// The employee may still set their own, which waits as before.
	send("owner", http.MethodPut, "/staff/me/photo", "image/png", picture(100), 200)
	pending("head", 1)
	call("head", "POST", "/staff/photo-reviews/"+ownerEmployee+"/approve", "", 200)
	if back := profile("owner", ownerEmployee); back.PhotoVersion == "" {
		t.Fatalf("the photo did not come back after approval")
	}

	// With approval switched off again, the next upload is in use at once.
	db.Exec("UPDATE school_settings SET staff_photo_approval = false WHERE id = 1")
	send("owner", http.MethodPut, "/staff/me/photo", "image/png", picture(110), 200)
	last := profile("owner", ownerEmployee)
	if last.PhotoStatus == "pending" || last.PhotoNeedsApproval {
		t.Fatalf("with approval off: status %q needs approval %v", last.PhotoStatus, last.PhotoNeedsApproval)
	}
	pending("head", 0)
}
