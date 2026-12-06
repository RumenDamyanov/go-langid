package langid

import (
	"sort"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	profileSize     = 300
	distanceCeiling = 300
	minTrigrams     = 8
	winnerGapNum    = 5
	winnerGapDen    = 100
	splitBandNum    = 5
	splitBandDen    = 100
)

type token struct {
	text     string
	sentence bool
}

type analysis struct {
	decisive bool
	rows     []shareRow
}

type shareRow struct {
	code  string
	share uint64
}

func analyze(text string, config Config, selected []profile) (analysis, error) {
	words := tokenize(text, profiles().casefold)
	letters := 0
	for _, word := range words {
		letters += utf8.RuneCountInString(word.text)
	}
	if letters < config.minLetters {
		return analysis{}, errTooShort(letters, config.minLetters)
	}
	byScript := map[string][]profile{}
	for _, item := range selected {
		byScript[item.script] = append(byScript[item.script], item)
	}
	counts := map[string]uint64{}
	for _, chunk := range chunkWords(words, config) {
		script, ok := majorityScript(chunk)
		if !ok {
			continue
		}
		candidatesProfiles, ok := byScript[script]
		if !ok {
			continue
		}
		sample := ranked(trigramCounts(chunk))
		if len(sample) < minTrigrams {
			continue
		}
		type scored struct {
			distance uint64
			code     string
		}
		candidates := make([]scored, 0, len(candidatesProfiles))
		for _, item := range candidatesProfiles {
			candidates = append(candidates, scored{distance: trigramDistance(sample, item.ranks), code: item.code})
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			if candidates[i].distance != candidates[j].distance {
				return candidates[i].distance < candidates[j].distance
			}
			return candidates[i].code < candidates[j].code
		})
		chunkLetters := uint64(0)
		for _, word := range chunk {
			chunkLetters += uint64(utf8.RuneCountInString(word.text))
		}
		bestDistance := candidates[0].distance
		bestCode := candidates[0].code
		sole := len(candidates) == 1 || (candidates[1].distance-bestDistance)*winnerGapDen >= candidates[1].distance*winnerGapNum
		if sole {
			counts[bestCode] += chunkLetters
			continue
		}
		var band []scored
		for _, candidate := range candidates {
			if candidate.distance*splitBandDen <= bestDistance*(splitBandDen+splitBandNum) {
				band = append(band, candidate)
			}
		}
		weights := make([]uint64, len(band))
		for i, candidate := range band {
			weights[i] = 1_000_000 / (candidate.distance + 1)
		}
		shares := allocate(chunkLetters, weights)
		for i, share := range shares {
			counts[band[i].code] += share
		}
	}
	var total uint64
	for _, count := range counts {
		total += count
	}
	if total == 0 {
		return analysis{}, errNoText()
	}
	return decide(apportion(counts, 10_000), config), nil
}

func apportion(counts map[string]uint64, target uint64) []shareRow {
	var total uint64
	for _, count := range counts {
		total += count
	}
	if total == 0 {
		return nil
	}
	type rawRow struct {
		code      string
		points    uint64
		remainder uint64
	}
	rows := make([]rawRow, 0, len(counts))
	for code, count := range counts {
		if count == 0 {
			continue
		}
		exact := count * target
		rows = append(rows, rawRow{code: code, points: exact / total, remainder: exact % total})
	}
	var assigned uint64
	for _, row := range rows {
		assigned += row.points
	}
	shortfall := target - assigned
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].remainder != rows[j].remainder {
			return rows[i].remainder > rows[j].remainder
		}
		return rows[i].code < rows[j].code
	})
	for index := range rows {
		if uint64(index) < shortfall {
			rows[index].points++
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].points != rows[j].points {
			return rows[i].points > rows[j].points
		}
		return rows[i].code < rows[j].code
	})
	out := make([]shareRow, len(rows))
	for i, row := range rows {
		out[i] = shareRow{code: row.code, share: row.points}
	}
	return out
}

func decide(rows []shareRow, config Config) analysis {
	kept := make([]shareRow, 0, len(rows))
	for _, row := range rows {
		if row.share >= uint64(config.noiseFloor) {
			kept = append(kept, row)
		}
	}
	if len(kept) == 0 && len(rows) > 0 {
		kept = rows[:1]
	}
	counts := map[string]uint64{}
	for _, row := range kept {
		counts[row.code] = row.share
	}
	renormalized := apportion(counts, 10_000)
	top := renormalized[0].share
	var second uint64
	if len(renormalized) > 1 {
		second = renormalized[1].share
	}
	decisive := top >= uint64(config.minShare) && top-second >= uint64(config.minMargin)
	return analysis{decisive: decisive, rows: renormalized}
}

func trigramDistance(sample []string, ranks map[string]uint32) uint64 {
	var total uint64
	for index, trigram := range sample {
		if rank, ok := ranks[trigram]; ok {
			delta := int64(index) - int64(rank)
			if delta < 0 {
				delta = -delta
			}
			total += uint64(delta)
		} else {
			total += distanceCeiling
		}
	}
	return total
}

func ranked(counts map[string]uint64) []string {
	type item struct {
		trigram string
		count   uint64
	}
	items := make([]item, 0, len(counts))
	for trigram, count := range counts {
		items = append(items, item{trigram, count})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].count != items[j].count {
			return items[i].count > items[j].count
		}
		return items[i].trigram < items[j].trigram
	})
	if len(items) > profileSize {
		items = items[:profileSize]
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.trigram
	}
	return out
}

func trigramCounts(words []token) map[string]uint64 {
	counts := map[string]uint64{}
	for _, word := range words {
		if word.text == "" {
			continue
		}
		runes := []rune{'_'}
		runes = append(runes, []rune(word.text)...)
		runes = append(runes, '_')
		for i := 0; i+2 < len(runes); i++ {
			trigram := string(runes[i : i+3])
			counts[trigram]++
		}
	}
	return counts
}

func chunkWords(words []token, config Config) [][]token {
	words = splitLongWords(words, config.chunkChars)
	var chunks [][]token
	var current []token
	letters := 0
	for _, word := range words {
		wordLetters := utf8.RuneCountInString(word.text)
		sentence := word.sentence
		current = append(current, word)
		letters += wordLetters
		if (sentence && letters >= config.minChunkLetters) || letters >= config.chunkChars {
			chunks = append(chunks, current)
			current = nil
			letters = 0
		}
	}
	if len(current) > 0 {
		extra := 0
		for _, word := range current {
			extra += utf8.RuneCountInString(word.text)
		}
		if len(chunks) > 0 && extra < config.minChunkLetters {
			chunks[len(chunks)-1] = append(chunks[len(chunks)-1], current...)
		} else {
			chunks = append(chunks, current)
		}
	}
	return chunks
}

func splitLongWords(words []token, chunkChars int) []token {
	var pieces []token
	for _, word := range words {
		chars := []rune(word.text)
		if len(chars) <= chunkChars {
			pieces = append(pieces, word)
			continue
		}
		for start := 0; start < len(chars); start += chunkChars {
			end := start + chunkChars
			if end > len(chars) {
				end = len(chars)
			}
			pieces = append(pieces, token{
				text:     string(chars[start:end]),
				sentence: word.sentence && end >= len(chars),
			})
		}
	}
	return pieces
}

func allocate(total uint64, weights []uint64) []uint64 {
	points := make([]uint64, len(weights))
	if total == 0 || len(weights) == 0 {
		return points
	}
	var weightSum uint64
	for _, weight := range weights {
		weightSum += weight
	}
	if weightSum == 0 {
		return points
	}
	raw := make([]uint64, len(weights))
	for i, weight := range weights {
		exact := total * weight
		points[i] = exact / weightSum
		raw[i] = exact % weightSum
	}
	var assigned uint64
	for _, point := range points {
		assigned += point
	}
	shortfall := total - assigned
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		left, right := order[i], order[j]
		if raw[left] != raw[right] {
			return raw[left] > raw[right]
		}
		return left < right
	})
	for _, index := range order {
		if shortfall == 0 {
			break
		}
		points[index]++
		shortfall--
	}
	return points
}

func tokenize(text string, casefold map[rune]rune) []token {
	folded := fold(text, casefold)
	var words []token
	var current []rune
	sentence := false
	for _, ch := range folded {
		cp := uint32(ch)
		if scriptOf(cp) != "" || (len(current) > 0 && isMark(cp)) {
			current = append(current, ch)
			continue
		}
		if len(current) > 0 {
			if isSentenceEnd(ch) {
				sentence = true
			}
			words = append(words, token{text: string(current), sentence: sentence})
			current = nil
			sentence = false
			continue
		}
		sentence = isSentenceEnd(ch)
	}
	if len(current) > 0 {
		words = append(words, token{text: string(current), sentence: sentence})
	}
	return words
}

func fold(text string, casefold map[rune]rune) string {
	normalized := norm.NFC.String(text)
	out := make([]rune, 0, utf8.RuneCountInString(normalized))
	for _, ch := range normalized {
		if mapped, ok := casefold[ch]; ok {
			out = append(out, mapped)
			continue
		}
		out = append(out, ch)
	}
	return string(out)
}

func isSentenceEnd(ch rune) bool {
	switch ch {
	case '.', '!', '?', '。', '！', '？', '…':
		return true
	default:
		return false
	}
}

func isMark(cp uint32) bool {
	return (cp >= 0x0300 && cp <= 0x036F) ||
		(cp >= 0x1AB0 && cp <= 0x1AFF) ||
		(cp >= 0x1DC0 && cp <= 0x1DFF) ||
		(cp >= 0x20D0 && cp <= 0x20FF) ||
		(cp >= 0xFE20 && cp <= 0xFE2F)
}

func scriptOf(cp uint32) string {
	switch {
	case (cp >= 0x0041 && cp <= 0x005A) || (cp >= 0x0061 && cp <= 0x007A) ||
		(cp >= 0x00C0 && cp <= 0x00D6) || (cp >= 0x00D8 && cp <= 0x00F6) ||
		(cp >= 0x00F8 && cp <= 0x024F) || (cp >= 0x1E00 && cp <= 0x1EFF) ||
		(cp >= 0x2C60 && cp <= 0x2C7F) || (cp >= 0xA720 && cp <= 0xA7FF) ||
		(cp >= 0xAB30 && cp <= 0xAB6F):
		return "Latin"
	case (cp >= 0x0400 && cp <= 0x04FF) || (cp >= 0x0500 && cp <= 0x052F) ||
		(cp >= 0x2DE0 && cp <= 0x2DFF) || (cp >= 0xA640 && cp <= 0xA69F):
		return "Cyrillic"
	case (cp >= 0x0370 && cp <= 0x03FF) || (cp >= 0x1F00 && cp <= 0x1FFF):
		return "Greek"
	case (cp >= 0x0600 && cp <= 0x06FF) || (cp >= 0x0750 && cp <= 0x077F) ||
		(cp >= 0x08A0 && cp <= 0x08FF) || (cp >= 0xFB50 && cp <= 0xFDFF) ||
		(cp >= 0xFE70 && cp <= 0xFEFF):
		return "Arabic"
	case cp >= 0x0590 && cp <= 0x05FF:
		return "Hebrew"
	case (cp >= 0x0900 && cp <= 0x097F) || (cp >= 0xA8E0 && cp <= 0xA8FF):
		return "Devanagari"
	case cp >= 0x0980 && cp <= 0x09FF:
		return "Bengali"
	case cp >= 0x0E00 && cp <= 0x0E7F:
		return "Thai"
	case (cp >= 0x1100 && cp <= 0x11FF) || (cp >= 0x3130 && cp <= 0x318F) ||
		(cp >= 0xA960 && cp <= 0xA97F) || (cp >= 0xAC00 && cp <= 0xD7AF) ||
		(cp >= 0xD7B0 && cp <= 0xD7FF):
		return "Hangul"
	case cp >= 0x3040 && cp <= 0x309F:
		return "Hiragana"
	case (cp >= 0x30A0 && cp <= 0x30FF) || (cp >= 0x31F0 && cp <= 0x31FF):
		return "Katakana"
	case (cp >= 0x3400 && cp <= 0x4DBF) || (cp >= 0x4E00 && cp <= 0x9FFF) ||
		(cp >= 0xF900 && cp <= 0xFAFF):
		return "Han"
	case (cp >= 0x10A0 && cp <= 0x10FF) || (cp >= 0x2D00 && cp <= 0x2D2F):
		return "Georgian"
	case cp >= 0x0530 && cp <= 0x058F:
		return "Armenian"
	default:
		return ""
	}
}

func majorityScript(words []token) (string, bool) {
	counts := map[string]uint64{}
	for _, word := range words {
		for _, ch := range word.text {
			script := scriptOf(uint32(ch))
			if script == "" {
				continue
			}
			switch script {
			case "Hiragana", "Katakana":
				script = "Kana"
			}
			counts[script]++
		}
	}
	if len(counts) == 0 {
		return "", false
	}
	hangul := counts["Hangul"]
	han := counts["Han"]
	kana := counts["Kana"]
	latin := counts["Latin"]
	if hangul > 0 && hangul >= han && hangul >= kana {
		return "Hangul", true
	}
	if kana > 0 && kana+han >= latin {
		return "Japanese", true
	}
	if han > 0 && han >= latin && kana == 0 && hangul == 0 {
		return "Han", true
	}
	plain := map[string]uint64{}
	for script, count := range counts {
		if script == "Kana" {
			continue
		}
		plain[script] = count
	}
	if kana > 0 {
		plain["Japanese"] += kana
	}
	type item struct {
		script string
		count  uint64
	}
	items := make([]item, 0, len(plain))
	for script, count := range plain {
		items = append(items, item{script, count})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].count != items[j].count {
			return items[i].count > items[j].count
		}
		return scriptPriority(items[i].script) < scriptPriority(items[j].script)
	})
	if len(items) == 0 {
		return "", false
	}
	return items[0].script, true
}

func scriptPriority(script string) int {
	switch script {
	case "Latin":
		return 0
	case "Cyrillic":
		return 1
	case "Greek":
		return 2
	case "Arabic":
		return 3
	case "Hebrew":
		return 4
	case "Devanagari":
		return 5
	case "Bengali":
		return 6
	case "Thai":
		return 7
	case "Han":
		return 8
	case "Japanese":
		return 9
	case "Hangul":
		return 10
	case "Georgian":
		return 11
	case "Armenian":
		return 12
	default:
		return 99
	}
}
