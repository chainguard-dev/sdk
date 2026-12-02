/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report

import (
	"cmp"
	"fmt"
)

// The fixed entry names.
const (
	RecordPath   = "report.yaml"
	MarkdownPath = "report.md"
	// RegisterPath and RegisterDataPath are the findings register the review
	// step adds; the pipeline never writes them.
	RegisterPath     = "register/findings-register.md"
	RegisterDataPath = "register/findings.yaml"
)

// The script kinds a validated finding carries.
const (
	ScriptReplay = "replay"
	ScriptOracle = "oracle"
)

// ScriptEntry is the zip entry that holds a finding's script of kind.
func ScriptEntry(id, kind string) string {
	return "findings/" + id + "/" + kind
}

// Limits bounds a report. One value applies to the writer and every reader.
//
// Callers do not pick limits: [DefaultLimits] is the policy. A zero field
// takes its default, which lets a test drive one guard at a small size.
type Limits struct {
	// MaxZipBytes bounds the zip as stored.
	MaxZipBytes int64
	// MaxEntries bounds the number of zip entries.
	MaxEntries int
	// MaxEntryBytes bounds one entry as it inflates, and MaxInflatedBytes all
	// of them together.
	MaxEntryBytes    int64
	MaxInflatedBytes int64
	// MaxRecordBytes bounds report.yaml, and MaxScriptBytes one script.
	MaxRecordBytes int64
	MaxScriptBytes int64
	// MaxRecordIndicators bounds the bytes in report.yaml that can open a YAML
	// node, so its parse fits in memory. Refusing duplicate and unknown keys
	// keeps the decode linear.
	MaxRecordIndicators int

	// MaxSources bounds a hunt's sources, as the datastore bounds its uploads.
	MaxSources int
	// MaxFindings bounds the validated findings, and MaxClosed the closed lines.
	MaxFindings int
	MaxClosed   int
	// MaxHelpers bounds a finding's helpers.
	MaxHelpers int
	// MaxOmitted bounds each count of list items a record leaves out.
	MaxOmitted int
	// MaxGaps, MaxAssumptions and MaxAnswers bound the assessment's lists, at
	// the assessment document's own caps.
	MaxGaps        int
	MaxAssumptions int
	MaxAnswers     int
	// MaxProseBytes bounds a prose field, MaxTextBytes any other text field,
	// and MaxPathBytes a path.
	MaxProseBytes int
	MaxTextBytes  int
	MaxPathBytes  int
}

// DefaultLimits is the v1alpha1 policy. It is the single place these values
// change; no call site sets its own. Changing a list cap is a format change,
// because an omitted count is checked against it.
func DefaultLimits() Limits {
	return Limits{
		MaxZipBytes:      32 << 20,
		MaxEntries:       512,
		MaxEntryBytes:    32 << 20,
		MaxInflatedBytes: 128 << 20,
		MaxRecordBytes:   8 << 20,
		MaxScriptBytes:   1 << 20,
		MaxSources:       64,
		MaxFindings:      128,
		MaxClosed:        1024,
		MaxHelpers:       64,
		MaxOmitted:       1 << 20,
		MaxGaps:          24,
		MaxAssumptions:   24,
		MaxAnswers:       8,
		MaxProseBytes:    32 << 10,
		MaxTextBytes:     8 << 10,
		MaxPathBytes:     4 << 10,

		// Over ten times what the list caps need, and one per 32 record bytes.
		MaxRecordIndicators: 1 << 18,
	}
}

// withDefaults fills every zero field from [DefaultLimits].
func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	return Limits{
		MaxZipBytes:      cmp.Or(l.MaxZipBytes, d.MaxZipBytes),
		MaxEntries:       cmp.Or(l.MaxEntries, d.MaxEntries),
		MaxEntryBytes:    cmp.Or(l.MaxEntryBytes, d.MaxEntryBytes),
		MaxInflatedBytes: cmp.Or(l.MaxInflatedBytes, d.MaxInflatedBytes),
		MaxRecordBytes:   cmp.Or(l.MaxRecordBytes, d.MaxRecordBytes),
		MaxScriptBytes:   cmp.Or(l.MaxScriptBytes, d.MaxScriptBytes),
		MaxSources:       cmp.Or(l.MaxSources, d.MaxSources),
		MaxFindings:      cmp.Or(l.MaxFindings, d.MaxFindings),
		MaxClosed:        cmp.Or(l.MaxClosed, d.MaxClosed),
		MaxHelpers:       cmp.Or(l.MaxHelpers, d.MaxHelpers),
		MaxOmitted:       cmp.Or(l.MaxOmitted, d.MaxOmitted),
		MaxGaps:          cmp.Or(l.MaxGaps, d.MaxGaps),
		MaxAssumptions:   cmp.Or(l.MaxAssumptions, d.MaxAssumptions),
		MaxAnswers:       cmp.Or(l.MaxAnswers, d.MaxAnswers),
		MaxProseBytes:    cmp.Or(l.MaxProseBytes, d.MaxProseBytes),
		MaxTextBytes:     cmp.Or(l.MaxTextBytes, d.MaxTextBytes),
		MaxPathBytes:     cmp.Or(l.MaxPathBytes, d.MaxPathBytes),

		MaxRecordIndicators: cmp.Or(l.MaxRecordIndicators, d.MaxRecordIndicators),
	}
}

// Reason is a stable code for why a report was refused. It is what a caller
// branches on and surfaces; the message is for a human.
type Reason string

// The refusal reasons.
const (
	// ReasonUnknownFormat is a record whose format is not [Format].
	ReasonUnknownFormat   Reason = "unknown-format"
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
	ReasonDigestMismatch  Reason = "digest-mismatch"
	// ReasonDisallowedYAML is an anchor, alias, merge key, explicit tag or
	// second document in report.yaml.
	ReasonDisallowedYAML Reason = "disallowed-yaml"
	ReasonInvalidRecord  Reason = "invalid-record"
	ReasonFieldTooLarge  Reason = "field-too-large"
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

func (e *Error) Error() string {
	if e.Entry != "" {
		return fmt.Sprintf("%s: %q: %s", e.Reason, e.Entry, e.err)
	}
	return fmt.Sprintf("%s: %s", e.Reason, e.err)
}

// Unwrap exposes the cause, so a zip or YAML error survives.
func (e *Error) Unwrap() error { return e.err }

func rejectf(reason Reason, entry, format string, args ...any) *Error {
	return &Error{Reason: reason, Entry: entry, err: fmt.Errorf(format, args...)}
}
