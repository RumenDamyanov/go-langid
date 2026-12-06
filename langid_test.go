package langid

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

type fixture struct {
	Paragraphs map[string]string  `json:"paragraphs"`
	QuoteFR    string             `json:"quote_fr"`
	Basis      map[string][][]any `json:"basis"`
	Decisive   map[string]bool    `json:"decisive"`
}

func loadFixture(t *testing.T) fixture {
	t.Helper()
	bytes, err := os.ReadFile("testdata/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var loaded fixture
	if err := json.Unmarshal(bytes, &loaded); err != nil {
		t.Fatal(err)
	}
	return loaded
}

func texts(loaded fixture) map[string]string {
	out := map[string]string{}
	for key, value := range loaded.Paragraphs {
		out[key] = value
	}
	out["quote"] = loaded.Paragraphs["en"] + " " + loaded.QuoteFR
	out["half"] = loaded.Paragraphs["en"] + "\n" + loaded.Paragraphs["fr"]
	out["four"] = loaded.Paragraphs["en"] + "\n" + loaded.Paragraphs["fr"] + "\n" + loaded.Paragraphs["de"] + "\n" + loaded.Paragraphs["sv"]
	return out
}

func TestSharedBasisPoints(t *testing.T) {
	loaded := loadFixture(t)
	samples := texts(loaded)
	config := NewConfig().WithShareScale(BasisPoints)
	detector := New(config)
	for key, expected := range loaded.Basis {
		result, err := detector.Detect(samples[key])
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		languages := result.Languages()
		if len(languages) != len(expected) {
			t.Fatalf("%s: got %d languages, want %d", key, len(languages), len(expected))
		}
		for i, row := range expected {
			code, _ := row[0].(string)
			share := uint32(row[1].(float64))
			if languages[i].Code() != code || languages[i].Share() != share {
				t.Fatalf("%s row %d: got %s %d, want %s %d", key, i, languages[i].Code(), languages[i].Share(), code, share)
			}
		}
		if result.IsDecisive() != loaded.Decisive[key] {
			t.Fatalf("%s decisive: got %v", key, result.IsDecisive())
		}
	}
}

func TestEnglishAndSplit(t *testing.T) {
	loaded := loadFixture(t)
	samples := texts(loaded)
	result, err := New(NewConfig()).Detect(loaded.Paragraphs["en"])
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsDecisive() {
		t.Fatal("english should be decisive")
	}
	language, ok := result.Language()
	if !ok || language.Code() != "en" || language.Name() != "English" || language.Share() != 100 {
		t.Fatalf("language %+v ok=%v", language, ok)
	}
	if result.Outcome().Code() != "en" || result.Primary().Code() != "en" {
		t.Fatal("outcome")
	}

	half, err := New(NewConfig()).Detect(samples["half"])
	if err != nil {
		t.Fatal(err)
	}
	if half.IsDecisive() || half.Primary().Code() != "en" || half.ShareOf("en") != 52 || half.ShareOf("fr") != 48 || half.ShareOf("de") != 0 {
		t.Fatalf("half %+v", half.Languages())
	}
	if _, ok := half.Language(); ok {
		t.Fatal("half should not name one language")
	}
	indexed := half.Indexed()
	if indexed.Mode != ByLanguage || indexed.ByLanguage[0].Code != "en" || indexed.ByLanguage[0].Share != 52 {
		t.Fatalf("indexed %+v", indexed)
	}

	byShare := New(NewConfig().WithIndexMode(ByShare))
	shareResult, err := byShare.Detect(samples["half"])
	if err != nil {
		t.Fatal(err)
	}
	rows := shareResult.Indexed().ByShare
	if rows[0].Share != 52 || rows[0].Code != "en" || rows[1].Share != 48 || rows[1].Code != "fr" {
		t.Fatalf("by share %+v", rows)
	}
	byOrder := New(NewConfig().WithIndexMode(ByOrder))
	orderResult, err := byOrder.Detect(samples["half"])
	if err != nil {
		t.Fatal(err)
	}
	ordered := orderResult.Indexed().ByOrder
	if ordered[0].Name() != "English" || ordered[1].Code() != "fr" || ordered[1].Share() != 48 {
		t.Fatalf("by order %+v", ordered)
	}
}

func TestThresholdsAndCatalog(t *testing.T) {
	loaded := loadFixture(t)
	samples := texts(loaded)
	config, err := NewConfig().WithShareScale(BasisPoints).WithNoiseFloor(2000)
	if err != nil {
		t.Fatal(err)
	}
	result, err := New(config).Detect(samples["sv"])
	if err != nil {
		t.Fatal(err)
	}
	if result.ShareOf("sv") != 10000 || result.ShareOf("nb") != 0 {
		t.Fatalf("noise %+v", result.Languages())
	}
	wide, err := NewConfig().WithMinMargin(9000)
	if err != nil {
		t.Fatal(err)
	}
	quote, err := New(wide).Detect(samples["quote"])
	if err != nil {
		t.Fatal(err)
	}
	if quote.IsDecisive() {
		t.Fatal("wide margin should stay inconclusive")
	}
	limited := New(NewConfig().WithMaxLanguages(1))
	four, err := limited.Detect(samples["four"])
	if err != nil {
		t.Fatal(err)
	}
	if four.IsDecisive() || len(four.Languages()) != 1 {
		t.Fatalf("max languages %+v decisive=%v", four.Languages(), four.IsDecisive())
	}
	if len(New(NewConfig()).Languages()) < 50 {
		t.Fatal("catalog")
	}
	only, err := NewConfig().WithOnlyLanguages([]string{"EN", "fr", "en"})
	if err != nil {
		t.Fatal(err)
	}
	if len(only.OnlyLanguages()) != 2 {
		t.Fatal(only.OnlyLanguages())
	}
	french, err := New(only).Detect(loaded.Paragraphs["fr"])
	if err != nil || !french.IsDecisive() || french.Primary().Code() != "fr" {
		t.Fatalf("only %+v %v", french, err)
	}
	unknown, err := NewConfig().WithOnlyLanguages([]string{"zz"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(unknown).Detect(loaded.Paragraphs["en"]); reason(err) != "unknown_language" {
		t.Fatal(err)
	}
	if _, err := New(NewConfig()).Detect("Hi"); reason(err) != "text_too_short" {
		t.Fatal(err)
	}
	if _, err := NewConfig().WithMinShare(10001); reason(err) != "invalid_config" {
		t.Fatal(err)
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notes, []byte("The library reads each file and estimates which language the text is written in. A short quotation should not change a consistent document about files and directories."), 0o644); err != nil {
		t.Fatal(err)
	}
	html := filepath.Join(dir, "page.html")
	body := "<html><head><style>body{color:red}</style></head><body><p>The library reads each file and estimates which language the text is written in. This paragraph talks about files and directories.</p><!-- hidden --><script>var x = 1</script></body></html>"
	if err := os.WriteFile(html, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	units := utf16.Encode([]rune("The library reads each file and estimates which language the text is written in. This paragraph talks about files and directories."))
	utf := []byte{0xFF, 0xFE}
	for _, unit := range units {
		utf = append(utf, byte(unit), byte(unit>>8))
	}
	encoded := filepath.Join(dir, "wide.txt")
	if err := os.WriteFile(encoded, utf, 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "scan.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF-1.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	detector := New(NewConfig())
	file, err := detector.DetectFile(notes)
	if err != nil || !file.IsDecisive() || file.Primary().Code() != "en" {
		t.Fatalf("file %+v %v", file, err)
	}
	page, err := detector.DetectFile(html)
	if err != nil || page.Primary().Code() != "en" {
		t.Fatalf("html %+v %v", page, err)
	}
	wide, err := detector.DetectFile(encoded)
	if err != nil || wide.Primary().Code() != "en" {
		t.Fatalf("utf16 %+v %v", wide, err)
	}
	batch, err := detector.DetectDirectory(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Detected()) != 3 || len(batch.Errors()) != 1 || reason(batch.Errors()[0].Err()) != "binary_document" {
		t.Fatalf("batch detected=%d errors=%d", len(batch.Detected()), len(batch.Errors()))
	}
	paths := detector.DetectPaths([]string{notes, filepath.Join(dir, "missing.txt")})
	if len(paths.Detected()) != 1 || reason(paths.Errors()[0].Err()) != "file_not_found" {
		t.Fatal(paths)
	}
	if _, err := detector.DetectFile(dir); reason(err) != "not_a_file" {
		t.Fatal(err)
	}
	if _, err := detector.DetectDirectory(notes, false); reason(err) != "not_a_directory" {
		t.Fatal(err)
	}
	if _, err := detector.DetectFile(""); reason(err) != "invalid_path" {
		t.Fatal(err)
	}
	if _, err := detector.Detect("%PDF-1.4 binary"); reason(err) != "binary_document" {
		t.Fatal(err)
	}
}

func reason(err error) string {
	typed, ok := err.(*Error)
	if !ok {
		return ""
	}
	return typed.Reason
}
