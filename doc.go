// Package langid identifies the main language of a text.
//
// A clear document returns one language code. When the top languages are too
// close, the result keeps the distribution. The scores are the ranked
// character-trigram distance described by Cavnar and Trenkle (1994). Profiles
// come from public-domain Universal Declaration of Human Rights translations.
//
// The same thresholds and profiles are implemented in rumenx/php-langid and
// the rumenx-langid Rust crate.
package langid
