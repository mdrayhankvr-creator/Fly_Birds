package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"
)

// requestIDKey is where the request's id sits in the gin context, for a
// handler that wants to mention it.
const requestIDKey = "request_id"

// requestIDHeader is sent back on every answer, so a person reporting a
// failure can quote the same id the log holds.
const requestIDHeader = "X-Request-Id"

// requestLog gives every request an id and writes a line for every answer the
// server itself failed to give — a 500 or above, including a panic the
// recovery middleware turned into one. The line carries the id, the method,
// the route *pattern* rather than the path, the status and the error. The
// pattern is deliberate: `/students/:id` says which code failed without
// recording whose record was being read, and nothing else about the request
// (no query, no body, no headers, no address) is logged, so no credential and
// no personal detail reaches the log. Successful requests stay with
// gin.Logger().
func requestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := safeRequestID(c.GetHeader(requestIDHeader))
		if id == "" {
			id = newRequestID()
		}
		c.Set(requestIDKey, id)
		c.Header(requestIDHeader, id)
		c.Next()
		status := c.Writer.Status()
		if status < 500 {
			return
		}
		route := c.FullPath()
		if route == "" {
			route = "(no route)"
		}
		slog.Error("request failed",
			"request_id", id,
			"method", c.Request.Method,
			"route", route,
			"status", status,
			"error", requestErrors(c))
	}
}

// requestErrors is what went wrong, as the handlers reported it: the errors
// they attached with c.Error, newest first, or a bare note when a handler
// answered 500 without saying why.
func requestErrors(c *gin.Context) string {
	if len(c.Errors) == 0 {
		return "no error recorded"
	}
	messages := make([]string, 0, len(c.Errors))
	for _, e := range c.Errors {
		if e.Err == nil {
			continue
		}
		messages = append(messages, e.Err.Error())
	}
	if len(messages) == 0 {
		return "no error recorded"
	}
	return strings.Join(messages, "; ")
}

// safeRequestID accepts an id from a reverse proxy, but only a short, plain
// one: an id is logged, and a log line must not carry whatever a client feels
// like sending.
func safeRequestID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 64 {
		return ""
	}
	for _, r := range raw {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return ""
	}
	return raw
}

func newRequestID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(buf[:])
}

// RequestID is the id of the request being served, for a handler that wants
// to name it. Empty outside a request.
func RequestID(c *gin.Context) string {
	id, _ := c.Get(requestIDKey)
	text, _ := id.(string)
	return text
}

// panicError describes a recovered panic for the request log.
func panicError(recovered any) error {
	if err, ok := recovered.(error); ok && err != nil {
		return err
	}
	return fmt.Errorf("panic: %v", recovered)
}
