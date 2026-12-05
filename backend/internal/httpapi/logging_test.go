package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// A failure nobody can see is a failure nobody fixes: every answer of 500 or
// above must leave one line in the backend log naming the request, the route
// and the cause, and must carry its id back to whoever was refused.
func TestServerErrorsAreLogged(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var captured bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&captured, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	router := gin.New()
	router.Use(requestLog(), gin.CustomRecovery(func(c *gin.Context, recovered any) {
		serverError(c, panicError(recovered))
		c.Abort()
	}))
	router.GET("/students/:id/fail", func(c *gin.Context) {
		serverError(c, errors.New("the database refused the query"))
	})
	router.GET("/panic", func(_ *gin.Context) { panic("a nil map somewhere") })
	router.GET("/fine", func(c *gin.Context) { success(c, http.StatusOK, "ok") })

	lines := func() []map[string]any {
		out := []map[string]any{}
		for _, raw := range strings.Split(strings.TrimSpace(captured.String()), "\n") {
			if raw == "" {
				continue
			}
			var line map[string]any
			if err := json.Unmarshal([]byte(raw), &line); err != nil {
				t.Fatalf("log line is not JSON: %q", raw)
			}
			out = append(out, line)
		}
		return out
	}

	// A handler's own 500.
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/students/11111111-1111-4111-8111-111111111111/fail", nil))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", recorder.Code)
	}
	id := recorder.Header().Get(requestIDHeader)
	if id == "" {
		t.Fatal("the answer carries no request id")
	}
	if strings.Contains(recorder.Body.String(), "database refused") {
		t.Fatalf("the cause leaked into the answer: %s", recorder.Body.String())
	}
	logged := lines()
	if len(logged) != 1 {
		t.Fatalf("expected one log line, got %d", len(logged))
	}
	line := logged[0]
	if line["request_id"] != id {
		t.Fatalf("the log line does not carry the id the caller was given: %v vs %s", line["request_id"], id)
	}
	if line["route"] != "/students/:id/fail" {
		t.Fatalf("route: %v", line["route"])
	}
	if line["method"] != http.MethodGet || line["status"] != float64(500) {
		t.Fatalf("method and status: %v %v", line["method"], line["status"])
	}
	if text, _ := line["error"].(string); !strings.Contains(text, "the database refused the query") {
		t.Fatalf("error: %v", line["error"])
	}
	// The path itself is not in the log: the route pattern stands in for it,
	// so no identifier of a person's record is written down.
	if strings.Contains(captured.String(), "11111111-1111-4111-8111-111111111111") {
		t.Fatal("the log line carries the record id from the path")
	}

	// A panic.
	captured.Reset()
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("panic status %d", recorder.Code)
	}
	logged = lines()
	if len(logged) != 1 {
		t.Fatalf("expected one log line for the panic, got %d", len(logged))
	}
	if text, _ := logged[0]["error"].(string); !strings.Contains(text, "a nil map somewhere") {
		t.Fatalf("panic error: %v", logged[0]["error"])
	}
	if logged[0]["route"] != "/panic" {
		t.Fatalf("panic route: %v", logged[0]["route"])
	}

	// An answer that worked writes nothing.
	captured.Reset()
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/fine", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d", recorder.Code)
	}
	if strings.TrimSpace(captured.String()) != "" {
		t.Fatalf("a successful request was logged as a failure: %s", captured.String())
	}
	if recorder.Header().Get(requestIDHeader) == "" {
		t.Fatal("a successful answer carries no request id")
	}
}

// A proxy may pass an id in, but only a short and plain one: whatever arrives
// in the header ends up in a log line.
func TestRequestIDFromTheClientIsRestricted(t *testing.T) {
	for raw, want := range map[string]string{
		"abc-123_XYZ":              "abc-123_XYZ",
		"":                         "",
		"  spaced  ":               "spaced",
		"has space":                "",
		"newline\ninjected":        "",
		"quote\"and{brace}":        "",
		strings.Repeat("a", 64):    strings.Repeat("a", 64),
		strings.Repeat("a", 65):    "",
		" trimmed-then-accepted  ": "trimmed-then-accepted",
	} {
		if got := safeRequestID(raw); got != want {
			t.Fatalf("safeRequestID(%q) = %q, want %q", raw, got, want)
		}
	}
	if newRequestID() == newRequestID() {
		t.Fatal("generated ids repeat")
	}
}
