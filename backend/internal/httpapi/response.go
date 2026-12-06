package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func success(c *gin.Context, status int, data any) {
	c.JSON(status, gin.H{"data": data})
}

func failure(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": errorBody{Code: code, Message: message}})
}

// serverError answers 500 and keeps the cause for the request log, which is
// the only place it is written down: the body stays deliberately free of
// detail, because a stranger reading an error must learn nothing from it.
func serverError(c *gin.Context, err error) {
	if err != nil {
		_ = c.Error(err)
	}
	failure(c, http.StatusInternalServerError, "internal_error", "internal server error")
}
