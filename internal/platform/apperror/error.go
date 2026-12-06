package apperror

// Problem is the public JSON response for an API error. Code is stable for clients.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
