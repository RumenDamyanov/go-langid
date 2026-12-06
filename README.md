# go-langid

[![CI](https://github.com/RumenDamyanov/go-langid/actions/workflows/ci.yml/badge.svg)](https://github.com/RumenDamyanov/go-langid/actions/workflows/ci.yml)
[![CodeQL](https://github.com/RumenDamyanov/go-langid/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/RumenDamyanov/go-langid/actions/workflows/github-code-scanning/codeql)
[![Dependabot](https://github.com/RumenDamyanov/go-langid/actions/workflows/dependabot/dependabot-updates/badge.svg)](https://github.com/RumenDamyanov/go-langid/actions/workflows/dependabot/dependabot-updates)
[![codecov](https://codecov.io/gh/RumenDamyanov/go-langid/branch/master/graph/badge.svg)](https://codecov.io/gh/RumenDamyanov/go-langid)
[![Go Reference](https://pkg.go.dev/badge/go.rumenx.com/langid.svg)](https://pkg.go.dev/go.rumenx.com/langid)

`go.rumenx.com/langid` identifies the language of a text. A document that is clearly one language returns that language. When the leading languages are too close, the result is the distribution, with each language and its share.

The same thresholds, profiles, and result rules are implemented in [php-langid](https://github.com/RumenDamyanov/php-langid) and [rust-langid](https://github.com/RumenDamyanov/rust-langid).

## langid family

- [go-langid](https://github.com/RumenDamyanov/go-langid) — Go 1.25+ (this module)
- [php-langid](https://github.com/RumenDamyanov/php-langid) — PHP 8.3+
- [rust-langid](https://github.com/RumenDamyanov/rust-langid) — Rust crate

Module path: `go.rumenx.com/langid`. Composer name: `rumenx/php-langid`. Crate name: `rumenx-langid`.

## What it measures

The score is the ranked character-trigram distance from Cavnar & Trenkle (1994), the method used by the PEAR package `Text_LanguageDetect`. Text is split into sentence-sized chunks. Each chunk votes for the closest language in the same writing system, weighted by how many letters it contains. The votes become shares.

A result is one language when the top share is at least **55%** and it leads the next language by at least **15** percentage points. Both limits are basis points (`5500` and `1500`) and both can be changed. The check runs on basis points. Percent output is then rounded with the largest-remainder method, so a close split can display as `52` and `48` and still be inconclusive.

Profiles for 52 languages are built from public-domain Universal Declaration of Human Rights translations. The module reads text. It does not extract text from PDF or Office files. Pass the extracted text, or let a directory scan record those files as `binary_document`.

## Install

Go 1.25 or newer.

```bash
go get go.rumenx.com/langid
```

## One language, or a split

```go
detector := langid.New(langid.NewConfig())
result, err := detector.DetectFile("notes/sofia.txt")
if err != nil {
    log.Fatal(err)
}
if result.IsDecisive() {
    language, _ := result.Language()
    fmt.Println(language.Code())  // en
    fmt.Println(language.Name())  // English
    fmt.Println(language.Share()) // 100, meaning 100%
} else {
    for _, row := range result.Indexed().ByLanguage {
        fmt.Println(row.Code, row.Share)
    }
}
```

`Outcome` returns the language code when the result is decisive, and the indexed distribution when it is not.

```go
outcome := result.Outcome()
if outcome.Decisive() {
    fmt.Println(outcome.Code()) // en
}
```

`Primary` is the largest share even when the result is inconclusive. `Languages` is every language above the noise floor. `ShareOf("fr")` reads one share in the configured scale.

## How the distribution is indexed

```go
config := langid.NewConfig().
    WithIndexMode(langid.ByShare).
    WithShareScale(langid.Percent)
result, err := langid.New(config).Detect(mixed)
// result.Indexed().ByShare is [{52, "en"}, {48, "fr"}]
```

| Mode | Constant | Shape |
| --- | --- | --- |
| Language code, then share | `ByLanguage` (default) | `en 52`, `fr 48` |
| Share, then language code | `ByShare` | `52 en`, `48 fr` |
| Rank order | `ByOrder` | code, English name, and share |

`BasisPoints` uses integers from 0 to 10000 that sum to 10000. `Percent` uses integers from 0 to 100 that sum to 100. `WithMaxLanguages(3)` keeps the first rows and does not rescale them.

## A directory of files

```go
batch, err := detector.DetectDirectory("/documents", true)
for _, file := range batch.Files() {
    if !file.OK() {
        fmt.Println(file.Path(), file.Err().(*langid.Error).Reason)
        continue
    }
    fmt.Println(file.Path(), file.Detection().Primary().Code())
}
```

Text extensions are `txt`, `md`, `markdown`, `html`, `htm`, `xhtml`, `xml`, `csv`, `json`, `rst`, `log`, and `text`. HTML and XML are read with tags, scripts, and styles removed. UTF-8 and UTF-16 with a BOM are accepted.

`pdf`, `doc`, `docx`, `rtf`, `odt`, `ppt`, `pptx`, `xls`, and `xlsx` are reported as `binary_document`. Other extensions are omitted. Symbolic links and dotfiles are omitted. The default limit is 5 MiB per file and 5000 files in one directory. `DetectDirectory(path, false)` stays in that directory.

`DetectPaths` keeps going when one path fails. The reason codes are `text_too_short`, `no_classifiable_text`, `invalid_encoding`, `binary_document`, `file_not_found`, `file_too_large`, `unreadable`, `not_a_directory`, `not_a_file`, `invalid_path`, `invalid_config`, `unknown_language`, and `too_many_files`.

## Limit the languages

```go
config, err := langid.NewConfig().WithOnlyLanguages([]string{"en", "bg", "fr", "sv"})
detector := langid.New(config)
```

An unknown code returns `unknown_language`. A text whose writing system is outside that set returns `no_classifiable_text`.

`Languages()` lists the 52 shipped languages as code, name, and script.

## Defaults

| Setting | Default | Meaning |
| --- | --- | --- |
| `WithMinShare` | `5500` | Top language must reach 55% |
| `WithMinMargin` | `1500` | Lead over the second language, in basis points |
| `WithNoiseFloor` | `200` | Drop languages under 2%, then rescale |
| `WithMaxLanguages` | `0` | No cap |
| `WithChunkChars` | `280` | Target letters in a chunk |
| `WithMinChunkLetters` | `50` | Smaller trailing chunks merge backward |
| `WithMinLetters` | `40` | Shorter text is `text_too_short` |
| `WithMaxBytes` | `5242880` | File size limit |
| `WithMaxFiles` | `5000` | Directory listing limit |

A 51% / 49% split stays a distribution with these defaults, because the lead is about 2 points and the margin is 15. Raise `WithMinMargin` when a closer call should stay mixed. Lower it when a smaller lead should win.

## Development

```bash
make quality
make test-coverage
```

## Guides

Longer examples are published on the project wiki:

- [Examples](https://github.com/RumenDamyanov/go-langid/wiki/Examples)
- [Configuration](https://github.com/RumenDamyanov/go-langid/wiki/Configuration)
- [Files](https://github.com/RumenDamyanov/go-langid/wiki/Files)
- [Quick-Start](https://github.com/RumenDamyanov/go-langid/wiki/Quick-Start)

## Funding

[![Donate using Liberapay](https://liberapay.com/assets/widgets/donate.svg)](https://liberapay.com/RumenX/donate)

## License

MIT. See [LICENSE.md](LICENSE.md).
