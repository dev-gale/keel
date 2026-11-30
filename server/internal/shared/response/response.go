package response

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
)

type Envelope struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

type PageData struct {
	Items    any   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Envelope{Code: apperror.CodeOK, Message: "ok", Data: data, RequestID: contextx.RequestID(c.Request.Context())})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, Envelope{Code: apperror.CodeOK, Message: "created", Data: data, RequestID: contextx.RequestID(c.Request.Context())})
}

// OKNoData responds 200 with the standard envelope and no data payload
// (BE-P2-01 / X-7: the API never returns HTTP 204).
func OKNoData(c *gin.Context) {
	c.JSON(http.StatusOK, Envelope{Code: apperror.CodeOK, Message: "ok", RequestID: contextx.RequestID(c.Request.Context())})
}

func Fail(c *gin.Context, err error) {
	appErr := apperror.As(err)
	c.AbortWithStatusJSON(appErr.HTTPStatus, Envelope{Code: appErr.Code, Message: appErr.Message, RequestID: contextx.RequestID(c.Request.Context())})
}
