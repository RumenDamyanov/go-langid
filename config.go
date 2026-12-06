package langid

// IndexMode chooses how an inconclusive distribution is indexed.
type IndexMode int

const (
	// ByLanguage pairs the language code with its share.
	ByLanguage IndexMode = iota
	// ByShare pairs the share with the language code.
	ByShare
	// ByOrder is the rank-ordered rows, including the English name.
	ByOrder
)

// ShareScale is the integer scale used for reported shares.
type ShareScale int

const (
	// Percent reports whole percents that sum to 100.
	Percent ShareScale = iota
	// BasisPoints reports hundredths of a percent that sum to 10000.
	BasisPoints
)

// Config holds the thresholds and presentation options.
type Config struct {
	minShare        uint32
	minMargin       uint32
	noiseFloor      uint32
	maxLanguages    int
	indexMode       IndexMode
	shareScale      ShareScale
	chunkChars      int
	minChunkLetters int
	minLetters      int
	maxBytes        uint64
	maxFiles        int
	onlyLanguages   []string
}

// NewConfig returns the default thresholds: 55% share, 15 point lead, 2% noise floor.
func NewConfig() Config {
	return Config{
		minShare:        5500,
		minMargin:       1500,
		noiseFloor:      200,
		chunkChars:      280,
		minChunkLetters: 50,
		minLetters:      40,
		maxBytes:        5 * 1024 * 1024,
		maxFiles:        5000,
	}
}

// MinShare is the minimum share, in basis points, required to return one language.
func (c Config) MinShare() uint32 { return c.minShare }

// MinMargin is the minimum lead over the second language, in basis points.
func (c Config) MinMargin() uint32 { return c.minMargin }

// NoiseFloor drops languages below this share before the decisive check.
func (c Config) NoiseFloor() uint32 { return c.noiseFloor }

// MaxLanguages caps the returned rows. Zero keeps every language above the noise floor.
func (c Config) MaxLanguages() int { return c.maxLanguages }

// IndexMode is the distribution index.
func (c Config) IndexMode() IndexMode { return c.indexMode }

// ShareScale is percent or basis points.
func (c Config) ShareScale() ShareScale { return c.shareScale }

// ChunkChars is the target chunk size in letters.
func (c Config) ChunkChars() int { return c.chunkChars }

// MinChunkLetters is the smallest chunk kept on its own.
func (c Config) MinChunkLetters() int { return c.minChunkLetters }

// MinLetters is the minimum number of letters required to score a text.
func (c Config) MinLetters() int { return c.minLetters }

// MaxBytes is the largest file this detector will read.
func (c Config) MaxBytes() uint64 { return c.maxBytes }

// MaxFiles is the largest directory listing.
func (c Config) MaxFiles() int { return c.maxFiles }

// OnlyLanguages is the restricted code list, or nil when every profile is used.
func (c Config) OnlyLanguages() []string { return c.onlyLanguages }

// WithMinShare sets the minimum share in basis points.
func (c Config) WithMinShare(basisPoints uint32) (Config, error) {
	if err := assertRange(basisPoints, "min_share must be between 0 and 10000"); err != nil {
		return c, err
	}
	c.minShare = basisPoints
	return c, nil
}

// WithMinMargin sets the minimum lead in basis points.
func (c Config) WithMinMargin(basisPoints uint32) (Config, error) {
	if err := assertRange(basisPoints, "min_margin must be between 0 and 10000"); err != nil {
		return c, err
	}
	c.minMargin = basisPoints
	return c, nil
}

// WithNoiseFloor sets the noise floor in basis points.
func (c Config) WithNoiseFloor(basisPoints uint32) (Config, error) {
	if err := assertRange(basisPoints, "noise_floor must be between 0 and 10000"); err != nil {
		return c, err
	}
	c.noiseFloor = basisPoints
	return c, nil
}

// WithMaxLanguages caps how many languages are returned.
func (c Config) WithMaxLanguages(limit int) Config {
	c.maxLanguages = limit
	return c
}

// WithIndexMode chooses the distribution index.
func (c Config) WithIndexMode(mode IndexMode) Config {
	c.indexMode = mode
	return c
}

// WithShareScale chooses percent or basis points.
func (c Config) WithShareScale(scale ShareScale) Config {
	c.shareScale = scale
	return c
}

// WithChunkChars sets the target chunk size in letters.
func (c Config) WithChunkChars(chars int) (Config, error) {
	if chars < 20 {
		return c, errConfig("chunk_chars must be at least 20")
	}
	if c.minChunkLetters > chars {
		return c, errConfig("chunk_chars must be greater than or equal to min_chunk_letters")
	}
	c.chunkChars = chars
	return c, nil
}

// WithMinChunkLetters sets the smallest chunk that is kept on its own.
func (c Config) WithMinChunkLetters(letters int) (Config, error) {
	if letters < 1 {
		return c, errConfig("min_chunk_letters must be at least 1")
	}
	if letters > c.chunkChars {
		return c, errConfig("min_chunk_letters must be less than or equal to chunk_chars")
	}
	c.minChunkLetters = letters
	return c, nil
}

// WithMinLetters sets the minimum number of letters.
func (c Config) WithMinLetters(letters int) (Config, error) {
	if letters < 1 {
		return c, errConfig("min_letters must be at least 1")
	}
	c.minLetters = letters
	return c, nil
}

// WithMaxBytes sets the largest file size in bytes.
func (c Config) WithMaxBytes(bytes uint64) (Config, error) {
	if bytes < 1 {
		return c, errConfig("max_bytes must be at least 1")
	}
	c.maxBytes = bytes
	return c, nil
}

// WithMaxFiles sets the largest directory listing.
func (c Config) WithMaxFiles(files int) (Config, error) {
	if files < 1 {
		return c, errConfig("max_files must be at least 1")
	}
	c.maxFiles = files
	return c, nil
}

// WithOnlyLanguages considers only these language codes.
func (c Config) WithOnlyLanguages(codes []string) (Config, error) {
	if len(codes) == 0 {
		return c, errConfig("only_languages needs at least one code")
	}
	normalized := make([]string, 0, len(codes))
	for _, code := range codes {
		if code == "" {
			return c, errConfig("language codes cannot be empty")
		}
		lower := asciiLower(code)
		if !contains(normalized, lower) {
			normalized = append(normalized, lower)
		}
	}
	c.onlyLanguages = normalized
	return c, nil
}

func assertRange(value uint32, message string) error {
	if value > 10_000 {
		return errConfig(message)
	}
	return nil
}

func asciiLower(value string) string {
	out := make([]byte, len(value))
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch >= 'A' && ch <= 'Z' {
			ch += 32
		}
		out[i] = ch
	}
	return string(out)
}

func contains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}
