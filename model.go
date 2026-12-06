package langid

import (
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

//go:embed data/profiles.txt
var profilesText string

//go:embed data/casefold.tsv
var casefoldText string

type profile struct {
	code   string
	name   string
	script string
	ranks  map[string]uint32
}

type model struct {
	casefold map[rune]rune
	profiles []profile
}

var (
	loaded model
	once   sync.Once
)

func profiles() *model {
	once.Do(func() {
		loaded = loadModel()
	})
	return &loaded
}

func loadModel() model {
	casefold := map[rune]rune{}
	for _, line := range strings.Split(casefoldText, "\n") {
		if line == "" {
			continue
		}
		fromText, toText, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		from, errFrom := strconv.ParseUint(fromText, 16, 32)
		to, errTo := strconv.ParseUint(toText, 16, 32)
		if errFrom != nil || errTo != nil {
			continue
		}
		casefold[rune(from)] = rune(to)
	}
	var rows []profile
	for _, line := range strings.Split(profilesText, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 4 {
			continue
		}
		ranks := make(map[string]uint32, len(parts)-3)
		for index, trigram := range parts[3:] {
			ranks[trigram] = uint32(index)
		}
		rows = append(rows, profile{code: parts[0], name: parts[1], script: parts[2], ranks: ranks})
	}
	return model{casefold: casefold, profiles: rows}
}
