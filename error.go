package langid

import "fmt"

// Error is a failure while reading text or deciding its language.
type Error struct {
	Reason  string
	message string
}

func (e *Error) Error() string { return e.message }

func errTooShort(letters, minimum int) error {
	return &Error{
		Reason:  "text_too_short",
		message: fmt.Sprintf("the text has %d letters; at least %d are required", letters, minimum),
	}
}

func errNoText() error {
	return &Error{Reason: "no_classifiable_text", message: "the text has no classifiable letters in the selected languages"}
}

func errEncoding() error {
	return &Error{Reason: "invalid_encoding", message: "text is not valid UTF-8"}
}

func errBinary() error {
	return &Error{Reason: "binary_document", message: "the file is binary. extract the text before detecting its language"}
}

func errNotFound(path string) error {
	return &Error{Reason: "file_not_found", message: "file not found: " + path}
}

func errTooLarge(path string, bytes, maximum uint64) error {
	return &Error{Reason: "file_too_large", message: fmt.Sprintf("file is %d bytes; the limit is %d", bytes, maximum)}
}

func errUnreadable(path string) error {
	return &Error{Reason: "unreadable", message: "path cannot be read: " + path}
}

func errNotDir(path string) error {
	return &Error{Reason: "not_a_directory", message: "expected a directory: " + path}
}

func errNotFile(path string) error {
	return &Error{Reason: "not_a_file", message: "expected a file: " + path}
}

func errInvalidPath() error {
	return &Error{Reason: "invalid_path", message: "the path is empty or contains a NUL byte"}
}

func errConfig(message string) error {
	return &Error{Reason: "invalid_config", message: message}
}

func errUnknown(code string) error {
	return &Error{Reason: "unknown_language", message: "unknown language code: " + code}
}

func errTooMany(limit int) error {
	return &Error{Reason: "too_many_files", message: fmt.Sprintf("the directory has more than %d files", limit)}
}
