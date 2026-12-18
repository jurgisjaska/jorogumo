package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

func TestCreateRequest(t *testing.T) {
	e := echo.New()

	tests := []struct {
		name     string
		target   string
		expected *Request
	}{
		{
			name:   "defaults when no query params",
			target: "/items",
			expected: &Request{
				Page:    defaultPage,
				Limit:   defaultLimit,
				OrderBy: "",
				Order:   defaultOrder,
			},
		},
		{
			name:   "valid query params",
			target: "/items?page=3&limit=10&order_by=Created_At&order=DESC",
			expected: &Request{
				Page:    3,
				Limit:   10,
				OrderBy: "created_at",
				Order:   "desc",
			},
		},
		{
			name:   "invalid values fall back to defaults",
			target: "/items?page=-2&limit=0&order=invalid",
			expected: &Request{
				Page:    defaultPage,
				Limit:   defaultLimit,
				OrderBy: "",
				Order:   defaultOrder,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			got := CreateRequest(c)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestSuccess(t *testing.T) {
	req := &Request{Page: 2, Limit: 10}

	t.Run("single item", func(t *testing.T) {
		res := Success("OK", req)
		assert.Equal(t, statusSuccess, res.Status)
		assert.Equal(t, "OK", res.Data)
		assert.Equal(t, ResponseMetadata{Total: 1, Limit: 10, Page: 2, Pages: 1}, res.Metadata)
	})

	t.Run("slice data", func(t *testing.T) {
		items := []string{"a", "b", "c"}
		res := Success(items, &Request{Page: 1, Limit: 2})
		assert.Equal(t, statusSuccess, res.Status)
		assert.Equal(t, items, res.Data)
		assert.Equal(t, ResponseMetadata{Total: 3, Limit: 2, Page: 1, Pages: 2}, res.Metadata)
	})

	t.Run("pointer to slice", func(t *testing.T) {
		items := []int{1, 2, 3, 4}
		res := Success(&items, &Request{Page: 1, Limit: 2})
		assert.Equal(t, ResponseMetadata{Total: 4, Limit: 2, Page: 1, Pages: 2}, res.Metadata)
	})

	t.Run("empty slice has at least one page", func(t *testing.T) {
		res := Success([]string{}, &Request{Page: 1, Limit: 25})
		assert.Equal(t, ResponseMetadata{Total: 0, Limit: 25, Page: 1, Pages: 1}, res.Metadata)
	})

	t.Run("explicit total overrides slice length", func(t *testing.T) {
		res := Success([]string{"a", "b"}, &Request{Page: 1, Limit: 10}, 45)
		assert.Equal(t, ResponseMetadata{Total: 45, Limit: 10, Page: 1, Pages: 5}, res.Metadata)
	})
}

func TestErrorAndErrors(t *testing.T) {
	errResp := Error("Not Found")
	assert.Equal(t, statusError, errResp.Status)
	assert.Equal(t, "not found", errResp.Message)
	assert.Nil(t, errResp.Data)

	details := map[string]string{"email": "invalid"}
	errsResp := Errors("Validation Failed", details)
	assert.Equal(t, statusError, errsResp.Status)
	assert.Equal(t, "validation failed", errsResp.Message)
	assert.Equal(t, details, errsResp.Data)
}
