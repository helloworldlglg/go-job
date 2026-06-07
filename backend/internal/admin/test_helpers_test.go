package admin

import (
	"bytes"
	"io"
	"net/http/httptest"

	"github.com/gofiber/fiber/v2"
)

func postJSON(app *fiber.App, path string, body string) (int, string) {
	req := httptest.NewRequest("POST", path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(payload)
}
