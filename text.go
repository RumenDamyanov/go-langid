package langid

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var textExtensions = map[string]struct{}{
	"txt": {}, "md": {}, "markdown": {}, "html": {}, "htm": {}, "xhtml": {},
	"xml": {}, "csv": {}, "json": {}, "rst": {}, "log": {}, "text": {},
}

var binaryExtensions = map[string]struct{}{
	"pdf": {}, "doc": {}, "docx": {}, "rtf": {}, "odt": {}, "ppt": {}, "pptx": {}, "xls": {}, "xlsx": {},
}

var markupNeedles = []string{
	"<html", "<body", "<head", "<div", "<p>", "<p ", "<br", "<span", "</p", "</div",
	"<!doctype", "<?xml", "<script", "<style",
}

type extensionKind int

const (
	kindText extensionKind = iota
	kindBinary
	kindSkip
)

func readFile(path string, maxBytes uint64) (string, error) {
	if err := validatePath(path); err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errNotFound(path)
		}
		return "", errUnreadable(path)
	}
	if info.IsDir() {
		return "", errNotFile(path)
	}
	if !info.Mode().IsRegular() {
		return "", errUnreadable(path)
	}
	if uint64(info.Size()) > maxBytes {
		return "", errTooLarge(path, uint64(info.Size()), maxBytes)
	}
	bytes, err := os.ReadFile(path)
	if err != nil {
		return "", errUnreadable(path)
	}
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	decoded, err := decode(bytes)
	if err != nil {
		return "", err
	}
	return prepareString(decoded, extension)
}

func prepareString(text, extension string) (string, error) {
	if strings.HasPrefix(text, "%PDF") || strings.ContainsRune(text, 0) {
		return "", errBinary()
	}
	if looksLikeMarkup(text, extension) {
		return stripMarkup(text), nil
	}
	return text, nil
}

func collect(directory string, recursive bool, maxFiles int) ([]string, error) {
	if err := validatePath(directory); err != nil {
		return nil, err
	}
	info, err := os.Stat(directory)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errNotFound(directory)
		}
		return nil, errUnreadable(directory)
	}
	if !info.IsDir() {
		return nil, errNotDir(directory)
	}
	var paths []string
	if err := walk(directory, recursive, &paths); err != nil {
		return nil, err
	}
	sort.Strings(paths)
	if len(paths) > maxFiles {
		return nil, errTooMany(maxFiles)
	}
	return paths, nil
}

func kindOf(path string) extensionKind {
	name := filepath.Base(path)
	if strings.HasPrefix(name, ".") {
		return kindSkip
	}
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	if _, ok := binaryExtensions[extension]; ok {
		return kindBinary
	}
	if _, ok := textExtensions[extension]; ok {
		return kindText
	}
	return kindSkip
}

func walk(directory string, recursive bool, paths *[]string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return errUnreadable(directory)
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return errUnreadable(directory)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		if entry.IsDir() {
			if recursive {
				if err := walk(path, true, paths); err != nil {
					return err
				}
			}
			continue
		}
		if info.Mode().IsRegular() {
			*paths = append(*paths, path)
		}
	}
	return nil
}

func validatePath(path string) error {
	if path == "" || strings.ContainsRune(path, 0) {
		return errInvalidPath()
	}
	return nil
}

func decode(bytes []byte) (string, error) {
	if hasPrefix(bytes, []byte{0xEF, 0xBB, 0xBF}) {
		return decodeUTF8(bytes[3:])
	}
	if hasPrefix(bytes, []byte{0xFF, 0xFE}) {
		return decodeUTF16(bytes[2:], false)
	}
	if hasPrefix(bytes, []byte{0xFE, 0xFF}) {
		return decodeUTF16(bytes[2:], true)
	}
	if hasPrefix(bytes, []byte("%PDF")) || containsByte(bytes, 0) {
		return "", errBinary()
	}
	return decodeUTF8(bytes)
}

func decodeUTF8(bytes []byte) (string, error) {
	if !utf8.Valid(bytes) {
		return "", errEncoding()
	}
	return string(bytes), nil
}

func decodeUTF16(bytes []byte, bigEndian bool) (string, error) {
	if len(bytes)%2 != 0 {
		return "", errEncoding()
	}
	units := make([]uint16, len(bytes)/2)
	for i := 0; i < len(units); i++ {
		if bigEndian {
			units[i] = uint16(bytes[i*2])<<8 | uint16(bytes[i*2+1])
		} else {
			units[i] = uint16(bytes[i*2]) | uint16(bytes[i*2+1])<<8
		}
	}
	if !validUTF16(units) {
		return "", errEncoding()
	}
	return string(utf16.Decode(units)), nil
}

func validUTF16(units []uint16) bool {
	for i := 0; i < len(units); i++ {
		unit := units[i]
		if unit < 0xD800 || unit > 0xDFFF {
			continue
		}
		if unit > 0xDBFF || i+1 >= len(units) {
			return false
		}
		low := units[i+1]
		if low < 0xDC00 || low > 0xDFFF {
			return false
		}
		i++
	}
	return true
}

func looksLikeMarkup(text, extension string) bool {
	switch extension {
	case "html", "htm", "xhtml", "xml":
		return true
	}
	bytes := []byte(text)
	limit := len(bytes)
	if limit > 20_000 {
		limit = 20_000
	}
	for index := 0; index < limit; index++ {
		if bytes[index] != '<' {
			continue
		}
		for _, needle := range markupNeedles {
			if startsWithIgnoreCase(bytes, index, []byte(needle)) {
				return true
			}
		}
	}
	return false
}

func stripMarkup(text string) string {
	bytes := []byte(text)
	out := make([]byte, 0, len(bytes))
	index := 0
	for index < len(bytes) {
		if bytes[index] == '<' {
			if startsWithIgnoreCase(bytes, index, []byte("<!--")) {
				end := findSlice(bytes, index, []byte("-->"))
				if end < 0 {
					break
				}
				index = end + 3
				out = append(out, ' ')
				continue
			}
			if startsWithIgnoreCase(bytes, index, []byte("<![CDATA[")) {
				end := findSlice(bytes, index, []byte("]]>"))
				if end < 0 {
					break
				}
				out = append(out, bytes[index+9:end]...)
				index = end + 3
				continue
			}
			end := findByte(bytes, index, '>')
			if end < 0 {
				out = append(out, bytes[index:]...)
				break
			}
			name := tagName(bytes[index+1 : end])
			if name == "script" || name == "style" || name == "noscript" {
				index = findClosing(bytes, end+1, name)
				out = append(out, ' ')
				continue
			}
			out = append(out, ' ')
			index = end + 1
			continue
		}
		if bytes[index] == '&' {
			if replacement, next, ok := tryEntity(bytes, index); ok {
				out = append(out, replacement...)
				index = next
				continue
			}
			out = append(out, '&')
			index++
			continue
		}
		out = append(out, bytes[index])
		index++
	}
	if utf8.Valid(out) {
		return string(out)
	}
	return string([]rune(string(out)))
}

func tagName(body []byte) string {
	index := 0
	if len(body) > 0 && body[0] == '/' {
		index = 1
	}
	for index < len(body) && (body[index] == ' ' || body[index] == '\n' || body[index] == '\r' || body[index] == '\t') {
		index++
	}
	var name []byte
	for index < len(body) {
		code := body[index]
		if code >= 'A' && code <= 'Z' {
			name = append(name, code+32)
			index++
			continue
		}
		if code >= 'a' && code <= 'z' {
			name = append(name, code)
			index++
			continue
		}
		break
	}
	return string(name)
}

func findClosing(bytes []byte, from int, name string) int {
	needle := []byte("</" + name)
	index := from
	for index < len(bytes) {
		if bytes[index] == '<' && startsWithIgnoreCase(bytes, index, needle) {
			end := findByte(bytes, index, '>')
			if end < 0 {
				return len(bytes)
			}
			return end + 1
		}
		index++
	}
	return len(bytes)
}

func tryEntity(bytes []byte, start int) ([]byte, int, bool) {
	end := findByte(bytes, start, ';')
	if end < 0 || end-start > 32 {
		return nil, 0, false
	}
	body := bytes[start+1 : end]
	if len(body) == 0 {
		return nil, 0, false
	}
	if body[0] == '#' {
		codepoint, ok := numericEntity(body)
		if !ok {
			return nil, 0, false
		}
		ch, ok := entityChar(codepoint)
		if !ok {
			return nil, 0, false
		}
		buf := make([]byte, utf8.RuneLen(ch))
		utf8.EncodeRune(buf, ch)
		return buf, end + 1, true
	}
	named := map[string]string{
		"amp": "&", "lt": "<", "gt": ">", "quot": "\"", "apos": "'", "nbsp": " ",
	}
	value, ok := named[string(body)]
	if !ok {
		return nil, 0, false
	}
	return []byte(value), end + 1, true
}

func numericEntity(body []byte) (rune, bool) {
	if len(body) > 1 && (body[1] == 'x' || body[1] == 'X') {
		digits := string(body[2:])
		if digits == "" || !isHex(digits) {
			return 0, false
		}
		var value rune
		for _, ch := range digits {
			value *= 16
			switch {
			case ch >= '0' && ch <= '9':
				value += ch - '0'
			case ch >= 'a' && ch <= 'f':
				value += ch - 'a' + 10
			default:
				value += ch - 'A' + 10
			}
		}
		return value, true
	}
	digits := string(body[1:])
	if digits == "" || !isDigits(digits) {
		return 0, false
	}
	var value rune
	for _, ch := range digits {
		value = value*10 + (ch - '0')
	}
	return value, true
}

func entityChar(codepoint rune) (rune, bool) {
	if codepoint > 0x10FFFF || (codepoint >= 0xD800 && codepoint <= 0xDFFF) {
		return 0, false
	}
	if codepoint < 32 || codepoint == 0x7F || codepoint == 0xA0 {
		return ' ', true
	}
	return codepoint, true
}

func startsWithIgnoreCase(bytes []byte, offset int, needle []byte) bool {
	if offset+len(needle) > len(bytes) {
		return false
	}
	for index, expected := range needle {
		left := bytes[offset+index]
		right := expected
		if left >= 'A' && left <= 'Z' {
			left += 32
		}
		if right >= 'A' && right <= 'Z' {
			right += 32
		}
		if left != right {
			return false
		}
	}
	return true
}

func findByte(bytes []byte, from int, needle byte) int {
	for i := from; i < len(bytes); i++ {
		if bytes[i] == needle {
			return i
		}
	}
	return -1
}

func findSlice(bytes []byte, from int, needle []byte) int {
	if len(needle) == 0 || from >= len(bytes) {
		return -1
	}
	limit := len(bytes) - len(needle)
	for i := from; i <= limit; i++ {
		if string(bytes[i:i+len(needle)]) == string(needle) {
			return i
		}
	}
	return -1
}

func hasPrefix(bytes, prefix []byte) bool {
	if len(bytes) < len(prefix) {
		return false
	}
	for i := range prefix {
		if bytes[i] != prefix[i] {
			return false
		}
	}
	return true
}

func containsByte(bytes []byte, needle byte) bool {
	for _, b := range bytes {
		if b == needle {
			return true
		}
	}
	return false
}

func isHex(value string) bool {
	for _, ch := range value {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

func isDigits(value string) bool {
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}
