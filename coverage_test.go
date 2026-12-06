package langid

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigRanges(t *testing.T) {
	base := NewConfig()
	if base.MinShare() != 5500 || base.MinMargin() != 1500 || base.NoiseFloor() != 200 ||
		base.MaxLanguages() != 0 || base.IndexMode() != ByLanguage || base.ShareScale() != Percent ||
		base.ChunkChars() != 280 || base.MinChunkLetters() != 50 || base.MinLetters() != 40 ||
		base.MaxBytes() != 5*1024*1024 || base.MaxFiles() != 5000 || base.OnlyLanguages() != nil {
		t.Fatalf("defaults %+v", base)
	}
	updated, err := base.WithMinShare(0)
	if err != nil {
		t.Fatal(err)
	}
	updated, err = updated.WithMinChunkLetters(10)
	if err != nil {
		t.Fatal(err)
	}
	updated, err = updated.WithChunkChars(40)
	if err != nil {
		t.Fatal(err)
	}
	updated, err = updated.WithMinLetters(1)
	if err != nil {
		t.Fatal(err)
	}
	updated, err = updated.WithMaxBytes(1)
	if err != nil {
		t.Fatal(err)
	}
	updated, err = updated.WithMaxFiles(1)
	if err != nil {
		t.Fatal(err)
	}
	if updated.MinShare() != 0 || updated.ChunkChars() != 40 || updated.MinChunkLetters() != 10 ||
		updated.MinLetters() != 1 || updated.MaxBytes() != 1 || updated.MaxFiles() != 1 {
		t.Fatal(updated)
	}
	checks := []struct {
		err    error
		reason string
	}{
		{err: mustErr(base.WithChunkChars(19)), reason: "invalid_config"},
		{err: mustErr(base.WithMinChunkLetters(0)), reason: "invalid_config"},
		{err: mustErr(base.WithMinChunkLetters(281)), reason: "invalid_config"},
		{err: mustErr(base.WithMinLetters(0)), reason: "invalid_config"},
		{err: mustErr(base.WithMaxBytes(0)), reason: "invalid_config"},
		{err: mustErr(base.WithMaxFiles(0)), reason: "invalid_config"},
		{err: mustErr(base.WithOnlyLanguages(nil)), reason: "invalid_config"},
		{err: mustErr(base.WithOnlyLanguages([]string{""})), reason: "invalid_config"},
	}
	for _, check := range checks {
		if reason(check.err) != check.reason || check.err.Error() == "" {
			t.Fatal(check.err)
		}
	}
	smaller, err := updated.WithChunkChars(40)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := smaller.WithMinChunkLetters(41); reason(err) != "invalid_config" {
		t.Fatal(err)
	}
}

func TestScriptsMarkupAndFiles(t *testing.T) {
	scripts := " " + string([]rune{
		'α', 'ا', 'א', 'अ', 'ক', 'ก', '가', 'あ', 'ア', '漢', 'ა', 'ա',
		0x1E00, 0x2C60, 0xA720, 0xAB30, 0x0500, 0x2DE0, 0xA640, 0x1F00,
		0x0750, 0x08A0, 0xFB50, 0xFE70, 0xA8E0, 0x1100, 0x3131, 0xA960,
		0xD7B0, 0x31F0, 0x3400, 0xF900, 0x2D00,
	})
	english := strings.Repeat("language ", 8)
	if _, err := New(NewConfig()).Detect(english + scripts); err != nil && reason(err) != "no_classifiable_text" {
		t.Fatal(err)
	}
	only, err := NewConfig().WithOnlyLanguages([]string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(only).Detect(strings.Repeat("абвгдежзийклмнопрстуфхцчшщъьюя ", 3)); reason(err) != "no_classifiable_text" {
		t.Fatal(err)
	}
	if _, err := New(NewConfig()).Detect(strings.Repeat("あ", 80)); err != nil && reason(err) != "no_classifiable_text" {
		t.Fatal(err)
	}
	if _, err := New(NewConfig()).Detect(strings.Repeat("가", 80)); err != nil && reason(err) != "no_classifiable_text" {
		t.Fatal(err)
	}
	if _, err := New(NewConfig()).Detect(strings.Repeat("漢", 80)); err != nil && reason(err) != "no_classifiable_text" {
		t.Fatal(err)
	}
	longWord := strings.Repeat("language", 40)
	if _, err := New(NewConfig()).Detect(longWord); err != nil {
		t.Fatal(err)
	}
	html := `<div><![CDATA[The library reads each file and estimates which language the text is written in.]]></div> <p>Tom &amp; Jerry &#233; &#xE9;</p> <noscript>skip</noscript>`
	page, err := New(NewConfig()).Detect(html)
	if err != nil || page.Primary().Code() != "en" {
		t.Fatalf("%v %v", page, err)
	}
	plain, err := prepareString("<!-- never closed The library reads each file and estimates which language the text is written in today.", "html")
	if err != nil || strings.Contains(plain, "never") {
		t.Fatal(plain, err)
	}

	dir := t.TempDir()
	nested := filepath.Join(dir, "nested")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte(strings.Repeat("The library reads each file and estimates the language. ", 2))
	if err := os.WriteFile(filepath.Join(nested, "note.txt"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.txt"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skip.bin"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(nested, "note.txt"), filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	text := "The library reads each file and estimates which language the text is written in."
	encoded := []byte{0xFE, 0xFF}
	for _, r := range text {
		encoded = append(encoded, byte(r>>8), byte(r))
	}
	if err := os.WriteFile(filepath.Join(dir, "be.txt"), encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.txt"), []byte{0xFF, 0xFE, 0x41}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "odd.txt"), []byte{0xFF}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bom.txt"), []byte{0xEF, 0xBB, 0xBF, 'x'}, 0o644); err != nil {
		t.Fatal(err)
	}
	detector := New(NewConfig())
	batch, err := detector.DetectDirectory(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Files()) == 0 || batch.Files()[0].Path() == "" {
		t.Fatal(batch.Files())
	}
	found := false
	for _, file := range batch.Detected() {
		if file.Detection() != nil && strings.HasSuffix(file.Path(), "be.txt") && file.Detection().Primary().Code() == "en" {
			found = true
		}
	}
	if !found {
		t.Fatalf("utf16 be missing: %+v", batch.Files())
	}
	if _, err := detector.DetectFile(filepath.Join(dir, "bad.txt")); reason(err) != "invalid_encoding" {
		t.Fatal(err)
	}
	if _, err := detector.DetectFile(filepath.Join(dir, "odd.txt")); reason(err) != "invalid_encoding" {
		t.Fatal(err)
	}
	tiny, err := NewConfig().WithMaxBytes(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(tiny).DetectFile(filepath.Join(nested, "note.txt")); reason(err) != "file_too_large" || err.Error() == "" {
		t.Fatal(err)
	}
	limit, err := NewConfig().WithMaxFiles(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(limit).DetectDirectory(dir, true); reason(err) != "too_many_files" {
		t.Fatal(err)
	}
	if _, err := detector.DetectDirectory(filepath.Join(dir, "missing"), false); reason(err) != "file_not_found" {
		t.Fatal(err)
	}
	shallow, err := detector.DetectDirectory(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range shallow.Files() {
		if strings.Contains(file.Path(), "nested") {
			t.Fatal(file.Path())
		}
	}
	mixed := strings.Repeat("a", 40) + " " + strings.Repeat("α", 40)
	if _, err := New(NewConfig()).Detect(mixed); err != nil && reason(err) != "no_classifiable_text" {
		t.Fatal(err)
	}
	if _, err := NewConfig().WithMinMargin(10001); reason(err) != "invalid_config" {
		t.Fatal(err)
	}
	if _, err := NewConfig().WithNoiseFloor(10001); reason(err) != "invalid_config" {
		t.Fatal(err)
	}
	surrogate := filepath.Join(dir, "surrogate.txt")
	if err := os.WriteFile(surrogate, []byte{0xFF, 0xFE, 0x00, 0xD8}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := detector.DetectFile(surrogate); reason(err) != "invalid_encoding" {
		t.Fatal(err)
	}
	nul := filepath.Join(dir, "nul.txt")
	if err := os.WriteFile(nul, []byte{'a', 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := detector.DetectFile(nul); reason(err) != "binary_document" {
		t.Fatal(err)
	}
	stripped, err := prepareString(`<SCRIPT>alert(1)</SCRIPT><p>The library reads each file and estimates which language the text is written in. &#x110000; &#0;</p>`, "")
	if err != nil || strings.Contains(stripped, "alert") {
		t.Fatal(stripped, err)
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if _, err := detector.DetectDirectory(locked, false); reason(err) != "unreadable" {
		t.Fatal(err)
	}
	half := New(NewConfig()).mustHalf(t)
	if half.Outcome().Decisive() || half.Outcome().Distribution().Mode != ByLanguage {
		t.Fatal(half.Outcome())
	}
}

func (d *Detector) mustHalf(t *testing.T) *Detection {
	t.Helper()
	loaded := loadFixture(t)
	result, err := d.Detect(texts(loaded)["half"])
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func mustErr(_ Config, err error) error {
	return err
}
