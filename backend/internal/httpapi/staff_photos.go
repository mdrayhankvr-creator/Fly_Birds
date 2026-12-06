package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/auth"
)

// Staff photos that are waiting for approval: the employee's own view of
// theirs, and the head teacher's or administrator's queue.
func registerStaffPhotos(r *gin.RouterGroup, service *auth.Service, module gin.HandlerFunc, h *staffHandler) {
	own := RequirePermission(service, "staff:read_self")
	review := RequirePermission(service, "staff:photo_review")
	r.GET("/staff/me/photo-state", own, module, h.ownPhotoState)
	r.GET("/staff/me/photo-submission/image", own, module, h.ownPhotoSubmission)
	r.GET("/staff/photo-reviews", review, module, h.photoReviews)
	r.GET("/staff/photo-reviews/:id/image", review, module, h.photoReviewImage)
	r.POST("/staff/photo-reviews/:id/approve", review, module, h.approvePhoto)
	r.POST("/staff/photo-reviews/:id/reject", review, module, h.rejectPhoto)
}

// waitingPhoto sends a photo nobody has approved yet, so it is never cached.
func waitingPhoto(c *gin.Context, data []byte) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "image/jpeg", data)
}

func (h *staffHandler) ownPhotoState(c *gin.Context) {
	if !h.available(c) {
		return
	}
	state, err := h.service.OwnPhotoState(c.Request.Context(), staffViewer(c))
	if err != nil {
		staffError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	success(c, http.StatusOK, state)
}

func (h *staffHandler) ownPhotoSubmission(c *gin.Context) {
	if !h.available(c) {
		return
	}
	data, err := h.service.OwnPhotoSubmission(c.Request.Context(), staffViewer(c))
	if err != nil {
		staffError(c, err)
		return
	}
	waitingPhoto(c, data)
}

func (h *staffHandler) photoReviews(c *gin.Context) {
	if !h.available(c) {
		return
	}
	items, err := h.service.PendingPhotos(c.Request.Context(), staffViewer(c))
	if err != nil {
		staffError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	success(c, http.StatusOK, gin.H{"items": items, "total": len(items)})
}

func (h *staffHandler) photoReviewImage(c *gin.Context) {
	if !h.available(c) {
		return
	}
	data, err := h.service.ReviewPhotoImage(c.Request.Context(), staffViewer(c), c.Param("id"))
	if err != nil {
		staffError(c, err)
		return
	}
	waitingPhoto(c, data)
}

func (h *staffHandler) approvePhoto(c *gin.Context) {
	if !h.available(c) {
		return
	}
	if err := h.service.ApprovePhoto(c.Request.Context(), staffViewer(c), c.Param("id")); err != nil {
		staffError(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"status": "approved"})
}

func (h *staffHandler) rejectPhoto(c *gin.Context) {
	if !h.available(c) {
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if !decodeSchoolJSON(c, 4*1024, &input) {
		return
	}
	if err := h.service.RejectPhoto(c.Request.Context(), staffViewer(c), c.Param("id"), input.Reason); err != nil {
		staffError(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"status": "rejected"})
}
