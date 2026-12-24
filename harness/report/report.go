/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MarkdownPath is the package's report.md entry, the report itself.
const MarkdownPath = "report.md"

// Limits bounds a package zip. One value applies to the writer and every
// reader.
//
// Callers do not pick limits: [DefaultLimits] is the policy, and
// [ReadPackage] applies it.
type Limits struct {
	// MaxZipBytes bounds the zip as stored.
	MaxZipBytes int64
	// MaxEntries bounds the number of zip entries.
	MaxEntries int
	// MaxEntryBytes bounds one entry as it inflates, and MaxInflatedBytes all
	// of them together.
	MaxEntryBytes    int64
	MaxInflatedBytes int64
}

// DefaultLimits is the policy. It is the single place these values change;
// no call site sets its own.
func DefaultLimits() Limits {
	return Limits{
		MaxZipBytes:      32 << 20,
		MaxEntries:       16,
		MaxEntryBytes:    32 << 20,
		MaxInflatedBytes: 128 << 20,
	}
}

// Reason is a stable code for why a report was refused. It is what a caller
// branches on and surfaces; the message is for a human.
type Reason string

// The refusal reasons.
const (
	ReasonZipTooLarge     Reason = "zip-too-large"
	ReasonTooManyEntries  Reason = "too-many-entries"
	ReasonEntryTooLarge   Reason = "entry-too-large"
	ReasonInflateTooLarge Reason = "inflate-too-large"
	ReasonUnsafeName      Reason = "unsafe-entry-name"
	ReasonDuplicateEntry  Reason = "duplicate-entry"
	ReasonUnexpectedEntry Reason = "unexpected-entry"
	ReasonMissingEntry    Reason = "missing-entry"
	ReasonCompression     Reason = "unsupported-compression"
	ReasonEncrypted       Reason = "encrypted-entry"
	// ReasonMalformed is a zip that does not parse, or whose layout or header
	// values are not the ones the package doc's "The zip" section requires.
	ReasonMalformed Reason = "malformed-zip"
)

// Error is a report refusal.
type Error struct {
	// Reason is the stable code for the refusal.
	Reason Reason
	// Entry is the offending entry's name, when the refusal has one.
	Entry string

	err error
}

// Error quotes a message that holds a byte unsafe to print, such as one from
// a zip error, so the message is safe for a terminal or a log. Sprint keeps
// a caller-built Error with no cause from panicking.
func (e *Error) Error() string {
	msg := fmt.Sprint(e.err)
	if !utf8.ValidString(msg) || strings.ContainsFunc(msg, func(r rune) bool { return !unicode.IsPrint(r) }) {
		msg = strconv.Quote(msg)
	}
	if e.Entry != "" {
		return fmt.Sprintf("%s: %q: %s", e.Reason, e.Entry, msg)
	}
	return fmt.Sprintf("%s: %s", e.Reason, msg)
}

// Unwrap exposes the cause, so a zip error survives.
func (e *Error) Unwrap() error { return e.err }

func rejectf(reason Reason, entry, format string, args ...any) *Error {
	return &Error{Reason: reason, Entry: entry, err: fmt.Errorf(format, args...)}
}
