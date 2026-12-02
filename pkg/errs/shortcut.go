package errs

import "net/http"

// NewShortcutError returns a new shortcut api error with a human-readable message (shown raw in iOS Shortcuts)
func NewShortcutError(index int32, message string) *Error {
	return NewNormalError(NormalSubcategoryShortcut, index, http.StatusBadRequest, message)
}
