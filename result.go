package langid

// Language is one language and its share of the text.
type Language struct {
	code  string
	name  string
	share uint32
}

// Code is the ISO 639-1 code, for example en.
func (l Language) Code() string { return l.code }

// Name is the English name of the language.
func (l Language) Name() string { return l.name }

// Share is the share in the configured scale.
func (l Language) Share() uint32 { return l.share }

// CatalogLanguage is a language shipped with the profiles.
type CatalogLanguage struct {
	Code   string
	Name   string
	Script string
}

// Indexed is a distribution in the configured index mode.
type Indexed struct {
	Mode       IndexMode
	ByLanguage []CodeShare
	ByShare    []ShareCode
	ByOrder    []Language
}

// CodeShare is a language code and its share.
type CodeShare struct {
	Code  string
	Share uint32
}

// ShareCode is a share and the language code.
type ShareCode struct {
	Share uint32
	Code  string
}

// Outcome is one language, or the distribution when the lead is too small.
type Outcome struct {
	decisive     bool
	code         string
	distribution Indexed
}

// Decisive reports whether the outcome is a single language.
func (o Outcome) Decisive() bool { return o.decisive }

// Code is the language code when the result is decisive.
func (o Outcome) Code() string { return o.code }

// Distribution is the indexed rows when the result is inconclusive.
func (o Outcome) Distribution() Indexed { return o.distribution }

// Detection is the language decision for one text.
type Detection struct {
	decisive  bool
	languages []Language
	indexMode IndexMode
}

// IsDecisive reports whether one language leads by the configured margin.
func (d *Detection) IsDecisive() bool { return d.decisive }

// Language is the main language when the lead is large enough.
func (d *Detection) Language() (Language, bool) {
	if !d.decisive || len(d.languages) == 0 {
		return Language{}, false
	}
	return d.languages[0], true
}

// Primary is the language with the largest share, even when the result is inconclusive.
func (d *Detection) Primary() Language { return d.languages[0] }

// Languages are the languages above the noise floor, highest share first.
func (d *Detection) Languages() []Language { return d.languages }

// Outcome is the language code when the result is decisive, otherwise the indexed distribution.
func (d *Detection) Outcome() Outcome {
	if d.decisive {
		return Outcome{decisive: true, code: d.languages[0].code}
	}
	return Outcome{distribution: d.Indexed()}
}

// ShareOf returns the share for a language code, or zero when that language was dropped.
func (d *Detection) ShareOf(code string) uint32 {
	for _, language := range d.languages {
		if language.code == code {
			return language.share
		}
	}
	return 0
}

// Indexed returns the distribution in the configured index mode.
func (d *Detection) Indexed() Indexed {
	switch d.indexMode {
	case ByShare:
		rows := make([]ShareCode, len(d.languages))
		for i, language := range d.languages {
			rows[i] = ShareCode{Share: language.share, Code: language.code}
		}
		return Indexed{Mode: ByShare, ByShare: rows}
	case ByOrder:
		return Indexed{Mode: ByOrder, ByOrder: append([]Language(nil), d.languages...)}
	default:
		rows := make([]CodeShare, len(d.languages))
		for i, language := range d.languages {
			rows[i] = CodeShare{Code: language.code, Share: language.share}
		}
		return Indexed{Mode: ByLanguage, ByLanguage: rows}
	}
}

// FileDetection is one path from a directory or a list of paths.
type FileDetection struct {
	path      string
	detection *Detection
	err       error
}

// Path is the path that was requested.
func (f FileDetection) Path() string { return f.path }

// OK reports whether this path produced a detection.
func (f FileDetection) OK() bool { return f.detection != nil }

// Detection is the result when the file could be read and classified.
func (f FileDetection) Detection() *Detection { return f.detection }

// Err is set when the file was skipped or rejected.
func (f FileDetection) Err() error { return f.err }

// BatchResult is a per-file result. One unreadable file does not discard the rest.
type BatchResult struct {
	files []FileDetection
}

// Files is every recorded path, in listing order.
func (b BatchResult) Files() []FileDetection { return b.files }

// Detected is the paths that produced a detection.
func (b BatchResult) Detected() []FileDetection {
	var rows []FileDetection
	for _, file := range b.files {
		if file.OK() {
			rows = append(rows, file)
		}
	}
	return rows
}

// Errors is the paths that failed.
func (b BatchResult) Errors() []FileDetection {
	var rows []FileDetection
	for _, file := range b.files {
		if !file.OK() {
			rows = append(rows, file)
		}
	}
	return rows
}
