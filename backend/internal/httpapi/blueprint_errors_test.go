package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/blueprints"
)

func refusal(t *testing.T, err error) (int, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("PUT", "/exams/fourth-subject-policy", strings.NewReader("{}"))
	blueprintError(c, err)
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %q", recorder.Body.String())
	}
	return recorder.Code, body.Error.Code, body.Error.Message
}

// A refusal that knows what the administrator must put right has to say so.
// Flattening it into "invalid blueprint input" left the exam office with no
// way to tell which rule it had broken.
func TestInvalidReasonReachesTheAdministrator(t *testing.T) {
	reason := "the class offers more than one Religion Education course"
	status, code, message := refusal(t, fmt.Errorf("saving the policy: %w", &blueprints.InvalidReason{Reason: reason}))
	if status != 400 || code != "invalid_request" {
		t.Fatalf("status %d, code %q", status, code)
	}
	if message != reason {
		t.Fatalf("message %q, want the reason %q", message, reason)
	}
}

func TestInvalidReasonIsStillAnInvalidInput(t *testing.T) {
	err := &blueprints.InvalidReason{Reason: "something to fix"}
	if !errors.Is(err, blueprints.ErrInvalid) {
		t.Fatal("a reasoned refusal is no longer an invalid input, so older callers stop recognising it")
	}
	if !strings.Contains(err.Error(), "something to fix") {
		t.Fatalf("the reason is missing from the error text: %q", err.Error())
	}
}

// An ErrInvalid with nothing to add keeps the generic message: the API must
// not start quoting internal error text at the administrator.
func TestPlainInvalidInputKeepsTheGenericMessage(t *testing.T) {
	status, code, message := refusal(t, fmt.Errorf("deep inside: %w", blueprints.ErrInvalid))
	if status != 400 || code != "invalid_request" || message != "invalid blueprint input" {
		t.Fatalf("status %d, code %q, message %q", status, code, message)
	}
}
