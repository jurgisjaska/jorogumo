package api

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
)

// CustomHTTPErrorHandler handles HTTP errors and provides custom error responses in JSON.
func CustomHTTPErrorHandler(c *echo.Context, err error) {
	if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
		return
	}

	code := http.StatusInternalServerError
	message := http.StatusText(code)

	var he *echo.HTTPError
	var sc echo.HTTPStatusCoder
	switch {
	case errors.Is(err, sql.ErrNoRows):
		code = http.StatusNotFound
		message = http.StatusText(code)
	case errors.As(err, &he):
		if he.Code != 0 {
			code = he.Code
		}
		if he.Message != "" {
			message = he.Message
		} else {
			message = http.StatusText(code)
		}
	case errors.As(err, &sc):
		if tmp := sc.StatusCode(); tmp != 0 {
			code = tmp
			message = http.StatusText(code)
		}
	}

	var sendErr error
	if c.Request().Method == http.MethodHead {
		sendErr = c.NoContent(code)
	} else {
		sendErr = c.JSON(code, Error(message))
	}

	if sendErr != nil {
		c.Logger().Error("failed to send error response", "error", sendErr)
	}
}
