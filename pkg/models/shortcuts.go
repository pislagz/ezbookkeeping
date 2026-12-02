package models

// ShortcutExpenseCreateRequest represents all parameters of the quick expense request (for iOS Shortcuts)
type ShortcutExpenseCreateRequest struct {
	Amount   any    `json:"amount"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Account  string `json:"account"`
}

// ShortcutExpenseCreateResponse represents the response of the quick expense request
type ShortcutExpenseCreateResponse struct {
	Id      string `json:"id"`
	Message string `json:"message"`
}
