package models

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type ErrorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

func NewError(code, message string) ErrorResponse {
	return ErrorResponse{
		Error: ErrorBody{
			Code:    code,
			Message: message,
		},
	}
}

func NewValidationError(message string, fields map[string]string) ErrorResponse {
	return ErrorResponse{
		Error: ErrorBody{
			Code:    "validation_error",
			Message: message,
			Fields:  fields,
		},
	}
}

func WriteError(c *gin.Context, status int, code, message string) {
	c.JSON(status, NewError(code, message))
}

func WriteErrorWithFields(c *gin.Context, status int, code, message string, fields map[string]string) {
	c.JSON(status, ErrorResponse{
		Error: ErrorBody{
			Code:    code,
			Message: message,
			Fields:  fields,
		},
	})
}

func WriteValidationError(c *gin.Context, message string, fields map[string]string) {
	c.JSON(http.StatusBadRequest, NewValidationError(message, fields))
}
