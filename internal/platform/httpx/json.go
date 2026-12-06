package httpx

import (
	"encoding/json/v2"
	"net/http"

	"github.com/dev-sandip/GoQ/internal/platform/apperror"
)

// WriteJSON encodes the response before committing its HTTP status.
func WriteJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// WriteProblem sends the public error code and message as JSON.
func WriteProblem(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, apperror.Problem{Code: code, Message: message})
}
