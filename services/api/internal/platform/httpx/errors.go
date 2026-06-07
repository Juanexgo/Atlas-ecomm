// Package httpx maps domain errors to HTTP responses at the edge, keeping the
// domain free of transport concerns. Handlers call Fail(c, err).
package httpx

import (
	"errors"
	"net/http"

	"github.com/atlas-commerce/api/internal/modules/inventory/domain"
	"github.com/gin-gonic/gin"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// statusFor centralizes domain-error → HTTP-status mapping.
func statusFor(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrInsufficientStock):
		return http.StatusConflict, "insufficient_stock"
	case errors.Is(err, domain.ErrReservationNotFound):
		return http.StatusNotFound, "not_found"
	case errors.Is(err, domain.ErrConcurrentUpdate):
		return http.StatusConflict, "concurrent_update"
	case errors.Is(err, domain.ErrInvalidAdjustment):
		return http.StatusBadRequest, "invalid_adjustment"
	case errors.Is(err, domain.ErrNegativeStock):
		return http.StatusConflict, "negative_stock"
	case errors.Is(err, domain.ErrInvalidTransfer):
		return http.StatusBadRequest, "invalid_transfer"
	case errors.Is(err, domain.ErrTransferNotFound):
		return http.StatusNotFound, "transfer_not_found"
	case errors.Is(err, domain.ErrTransferNotOpen):
		return http.StatusConflict, "transfer_not_open"
	default:
		return http.StatusInternalServerError, "internal_error"
	}
}

func Fail(c *gin.Context, err error) {
	status, code := statusFor(err)
	msg := err.Error()
	if status == http.StatusInternalServerError {
		msg = "an unexpected error occurred"
	}
	c.AbortWithStatusJSON(status, ErrorBody{Code: code, Message: msg})
}

func FailValidation(c *gin.Context, err error) {
	c.AbortWithStatusJSON(http.StatusBadRequest, ErrorBody{Code: "validation_error", Message: err.Error()})
}
