package langid

// Detector identifies the language of a text.
type Detector struct {
	config Config
}

// New returns a detector with the given configuration.
func New(config Config) *Detector {
	return &Detector{config: config}
}

// Languages lists the profiles shipped with the module.
func (d *Detector) Languages() []CatalogLanguage {
	rows := profiles().profiles
	out := make([]CatalogLanguage, len(rows))
	for i, row := range rows {
		out[i] = CatalogLanguage{Code: row.code, Name: row.name, Script: row.script}
	}
	return out
}

// Detect scores a string. Markup is stripped when the text looks like HTML or XML.
func (d *Detector) Detect(text string) (*Detection, error) {
	plain, err := prepareString(text, "")
	if err != nil {
		return nil, err
	}
	return d.fromText(plain)
}

// DetectFile reads one text file.
func (d *Detector) DetectFile(path string) (*Detection, error) {
	text, err := readFile(path, d.config.maxBytes)
	if err != nil {
		return nil, err
	}
	return d.fromText(text)
}

// DetectPaths scores each path. One failure does not discard the rest.
func (d *Detector) DetectPaths(paths []string) BatchResult {
	files := make([]FileDetection, 0, len(paths))
	for _, path := range paths {
		detection, err := d.DetectFile(path)
		if err != nil {
			files = append(files, FileDetection{path: path, err: err})
			continue
		}
		files = append(files, FileDetection{path: path, detection: detection})
	}
	return BatchResult{files: files}
}

// DetectDirectory scores text files under a directory. Binary documents are recorded as errors.
func (d *Detector) DetectDirectory(directory string, recursive bool) (BatchResult, error) {
	paths, err := collect(directory, recursive, d.config.maxFiles)
	if err != nil {
		return BatchResult{}, err
	}
	var files []FileDetection
	for _, path := range paths {
		switch kindOf(path) {
		case kindSkip:
			continue
		case kindBinary:
			files = append(files, FileDetection{path: path, err: errBinary()})
		default:
			detection, err := d.DetectFile(path)
			if err != nil {
				files = append(files, FileDetection{path: path, err: err})
				continue
			}
			files = append(files, FileDetection{path: path, detection: detection})
		}
	}
	return BatchResult{files: files}, nil
}

func (d *Detector) fromText(text string) (*Detection, error) {
	selected, err := d.selectedProfiles()
	if err != nil {
		return nil, err
	}
	result, err := analyze(text, d.config, selected)
	if err != nil {
		return nil, err
	}
	rows := result.rows
	if d.config.shareScale == Percent {
		counts := map[string]uint64{}
		for _, row := range rows {
			counts[row.code] = row.share
		}
		rows = apportion(counts, 100)
	}
	if d.config.maxLanguages > 0 && len(rows) > d.config.maxLanguages {
		rows = rows[:d.config.maxLanguages]
	}
	names := map[string]string{}
	for _, profile := range profiles().profiles {
		names[profile.code] = profile.name
	}
	languages := make([]Language, len(rows))
	for i, row := range rows {
		name := names[row.code]
		if name == "" {
			name = row.code
		}
		languages[i] = Language{code: row.code, name: name, share: uint32(row.share)}
	}
	return &Detection{decisive: result.decisive, languages: languages, indexMode: d.config.indexMode}, nil
}

func (d *Detector) selectedProfiles() ([]profile, error) {
	all := profiles().profiles
	if len(d.config.onlyLanguages) == 0 {
		return all, nil
	}
	byCode := map[string]profile{}
	for _, item := range all {
		byCode[item.code] = item
	}
	selected := make([]profile, 0, len(d.config.onlyLanguages))
	for _, code := range d.config.onlyLanguages {
		item, ok := byCode[code]
		if !ok {
			return nil, errUnknown(code)
		}
		selected = append(selected, item)
	}
	return selected, nil
}
