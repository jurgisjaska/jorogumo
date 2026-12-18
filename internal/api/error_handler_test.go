package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type customStatusError struct {
	code int
}

func (e customStatusError) Error() string   { return "custom status error" }
func (e customStatusError) StatusCode() int { return e.code }

func TestCustomHTTPErrorHandler(t *testing.T) {
	tests := []struct {
		name         string
		method       string
		err          error
		wantCode     int
		wantMessage  string
		wantNoBody   bool
		preCommitted bool
	}{
		{
			name:        "echo HTTPError with message",
			method:      http.MethodGet,
			err:         echo.NewHTTPError(http.StatusBadRequest, "Invalid Payload"),
			wantCode:    http.StatusBadRequest,
			wantMessage: "invalid payload",
		},
		{
			name:        "echo HTTPError with empty message falls back to status text",
			method:      http.MethodGet,
			err:         echo.NewHTTPError(http.StatusForbidden, ""),
			wantCode:    http.StatusForbidden,
			wantMessage: "forbidden",
		},
		{
			name:        "direct sql.ErrNoRows maps to 404",
			method:      http.MethodGet,
			err:         sql.ErrNoRows,
			wantCode:    http.StatusNotFound,
			wantMessage: "not found",
		},
		{
			name:        "wrapped sql.ErrNoRows maps to 404",
			method:      http.MethodGet,
			err:         fmt.Errorf("find user: %w", sql.ErrNoRows),
			wantCode:    http.StatusNotFound,
			wantMessage: "not found",
		},
		{
			name:        "generic error maps to 500",
			method:      http.MethodGet,
			err:         errors.New("unexpected failure"),
			wantCode:    http.StatusInternalServerError,
			wantMessage: "internal server error",
		},
		{
			name:        "custom HTTPStatusCoder uses its status code",
			method:      http.MethodGet,
			err:         customStatusError{code: http.StatusConflict},
			wantCode:    http.StatusConflict,
			wantMessage: "conflict",
		},
		{
			name:       "HEAD request returns no body with resolved status",
			method:     http.MethodHead,
			err:        sql.ErrNoRows,
			wantCode:   http.StatusNotFound,
			wantNoBody: true,
		},
		{
			name:         "already committed response is ignored",
			method:       http.MethodGet,
			err:          echo.NewHTTPError(http.StatusBadRequest, "ignored"),
			wantCode:     http.StatusOK,
			preCommitted: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.HTTPErrorHandler = CustomHTTPErrorHandler

			req := httptest.NewRequest(tt.method, "/test", nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			if tt.preCommitted {
				require.NoError(t, c.String(http.StatusOK, "already sent"))
			}

			CustomHTTPErrorHandler(c, tt.err)

			assert.Equal(t, tt.wantCode, rec.Code)

			if tt.preCommitted {
				assert.Equal(t, "already sent", rec.Body.String())
				return
			}

			if tt.wantNoBody {
				assert.Empty(t, rec.Body.String())
				return
			}

			var resp Response
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
			assert.Equal(t, statusError, resp.Status)
			assert.Equal(t, tt.wantMessage, resp.Message)
		})
	}
}
