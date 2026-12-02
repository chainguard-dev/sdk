/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report

import (
	"bytes"
	"fmt"
	"iter"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Format is the only value [Record.Format] takes in this version.
const Format = "harness-report-v1alpha1"

// Record is report.yaml. Its fields are the complete list the format
// carries. Its text and prose fields may hold control characters; escape
// them before they reach a terminal or a log.
type Record struct {
	// Format is always [Format].
	Format     string       `yaml:"format"`
	Assessment Assessment   `yaml:"assessment"`
	Hunt       HuntSummary  `yaml:"hunt"`
	Found      Found        `yaml:"found"`
	Explored   Explored     `yaml:"explored"`
	Limits     LimitsReport `yaml:"limits"`
}

// The assessment verdicts. An empty verdict is a hunt whose target
// assessment produced no document, and its assessment holds nothing else.
const (
	VerdictViable                = "viable"
	VerdictViableWithAssumptions = "viable-with-assumptions"
	VerdictNeedsInput            = "needs-input"
	VerdictNotViable             = "not-viable"
)

// Assessment is the target assessment's final state: what was missing, what
// the hunt assumed, and how its questions were answered. A not-viable
// assessment ends the hunt with no findings.
type Assessment struct {
	Verdict     string       `yaml:"verdict"`
	Summary     string       `yaml:"summary,omitempty"`
	Missing     []Gap        `yaml:"missing,omitempty"`
	Assumptions []Assumption `yaml:"assumptions,omitempty"`
	Answers     []Answer     `yaml:"answers,omitempty"`
}

// How a gap bears on the verdict. The assessment document calls this the
// gap's severity; the report says impact so it never carries a severity key.
const (
	ImpactBlocker  = "blocker"
	ImpactDegrades = "degrades"
)

// Gap is one thing the hunt needed and the submission did not hold.
type Gap struct {
	Category string `yaml:"category"`
	// Impact is [ImpactBlocker] or [ImpactDegrades].
	Impact string `yaml:"impact"`
	Detail string `yaml:"detail"`
}

// Assumption is one thing the hunt assumed in place of a gap.
type Assumption struct {
	Category  string `yaml:"category"`
	Statement string `yaml:"statement"`
	Basis     string `yaml:"basis"`
}

// Who answered an assessment question.
const (
	AnsweredByCustomer = "customer"
	AnsweredByDefault  = "default"
)

// Answer is one assessment question and the option recorded for it.
type Answer struct {
	Question string `yaml:"question"`
	Answer   string `yaml:"answer"`
	By       string `yaml:"by"`
}

// How a hunt ended. The first three are the scan's end codes that reach the
// report phase; [StatusNotViable] is a hunt its target assessment ended.
const (
	StatusRootEnded     = "root-ended"
	StatusDeadline      = "deadline"
	StatusModelDeclined = "model-declined"
	StatusNotViable     = "not-viable"
)

// HuntSummary is what the hunt ran against and when.
type HuntSummary struct {
	// Status is one of the Status constants.
	Status string `yaml:"status"`
	// Sources are the hunt's uploads, in upload order.
	Sources []Source  `yaml:"sources"`
	Started time.Time `yaml:"started"`
	Ended   time.Time `yaml:"ended"`
}

// Source is one uploaded bundle a hunt ran against.
type Source struct {
	// TreeSHA256 is the bundle's tree hash, lowercase hex.
	TreeSHA256 string `yaml:"tree_sha256"`
	// Commit is the bundle manifest's 40-hex base commit, or empty.
	Commit         string `yaml:"commit,omitempty"`
	Dirty          bool   `yaml:"dirty"`
	IncludeIgnored bool   `yaml:"include_ignored"`
	// Files and Bytes are the bundle manifest's counts.
	Files int   `yaml:"files"`
	Bytes int64 `yaml:"bytes"`
}

// SourceName is the [Location.Source] that names the source at index i of
// [HuntSummary.Sources]: "s1" for the first.
func SourceName(i int) string {
	return "s" + strconv.Itoa(i+1)
}

// Pinned reports whether locations in this source name files at Commit. Only
// a clean tree packed without its ignored files matches the commit; a subset
// of it still does.
func (s Source) Pinned() bool {
	return s.Commit != "" && !s.Dirty && !s.IncludeIgnored
}

// Found is section 2: the validated findings, the ones that reach the
// objective first, with the section's prose.
type Found struct {
	Prose    string    `yaml:"prose,omitempty"`
	Findings []Finding `yaml:"findings,omitempty"`
	// FindingsOmitted counts the findings past [Limits.MaxFindings] that the
	// record leaves out; it is non-zero only when Findings is full.
	FindingsOmitted int `yaml:"findings_omitted,omitempty"`
}

// Finding is one validated finding, with exactly the fields the format
// carries for one.
type Finding struct {
	// ID is the finding's 32-character lowercase hex content hash.
	ID               string `yaml:"id"`
	Precondition     string `yaml:"precondition"`
	Postcondition    string `yaml:"postcondition"`
	Summary          string `yaml:"summary"`
	ReachesObjective bool   `yaml:"reaches_objective"`
	// Location is nil when the root cause named no path in the tree.
	Location      *Location  `yaml:"location,omitempty"`
	Cause         string     `yaml:"cause,omitempty"`
	KnownAdvisory string     `yaml:"known_advisory,omitempty"`
	Trials        int        `yaml:"trials"`
	LastTrial     TrialExits `yaml:"last_trial"`
	Replay        Script     `yaml:"replay"`
	Oracle        Script     `yaml:"oracle"`
	// Helpers are the lab files the scripts call, which the report does not
	// carry, as paths under /workspace/lab; a directory ends in "/".
	Helpers []string `yaml:"helpers,omitempty"`
	// HelpersOmitted counts the helpers past [Limits.MaxHelpers]; it is
	// non-zero only when Helpers is full.
	HelpersOmitted int    `yaml:"helpers_omitted,omitempty"`
	LabWarning     string `yaml:"lab_warning,omitempty"`
	Prose          string `yaml:"prose,omitempty"`
}

// Location is a root cause's place in one of the hunt's sources.
type Location struct {
	// Source is the [SourceName] of the source the path is in.
	Source string `yaml:"source"`
	// Path is slash-separated and relative to the source's root.
	Path string `yaml:"path"`
	// StartLine is 0 when only the path is known; EndLine equals StartLine
	// for one line and is 0 when StartLine is.
	StartLine int `yaml:"start_line,omitempty"`
	EndLine   int `yaml:"end_line,omitempty"`
}

// TrialExits is the last validation trial's exit codes.
type TrialExits struct {
	Control int `yaml:"control"`
	Replay  int `yaml:"replay"`
	Oracle  int `yaml:"oracle"`
}

// Script names a script's zip entry.
type Script struct {
	// Entry is [ScriptEntry] of the finding's ID and the script's kind.
	Entry string `yaml:"entry"`
	// Path is where the host staged the script, under /workspace/; empty is
	// the lab-root default.
	Path string `yaml:"path,omitempty"`
	// SHA256 is the entry's digest, lowercase hex.
	SHA256 string `yaml:"sha256"`
}

// Explored is section 3: how each act ended, one line per finding that was
// claimed or refuted, and prose on the surfaces that produced nothing.
type Explored struct {
	Acts   ActCounts    `yaml:"acts"`
	Closed []ClosedLine `yaml:"closed,omitempty"`
	// ClosedOmitted counts the closed lines past [Limits.MaxClosed]; it is
	// non-zero only when Closed is full.
	ClosedOmitted int    `yaml:"closed_omitted,omitempty"`
	Prose         string `yaml:"prose,omitempty"`
}

// ActCounts counts the hunt's acts by how each ended; each act counts once.
type ActCounts struct {
	Explored int `yaml:"explored"`
	Declined int `yaml:"declined"`
	Idle     int `yaml:"idle"`
	Errored  int `yaml:"errored"`
	Stopped  int `yaml:"stopped"`
	Cut      int `yaml:"cut"`
}

// The statuses of a closed line.
const (
	ClosedClaimed = "claimed"
	ClosedRefuted = "refuted"
)

// ClosedLine is a finding that was not validated. It carries no scripts.
type ClosedLine struct {
	ID      string `yaml:"id"`
	Summary string `yaml:"summary"`
	Status  string `yaml:"status"`
}

// LimitsReport is section 4, limits: what the hunt could not reach.
type LimitsReport struct {
	Declined int `yaml:"declined"`
	Errored  int `yaml:"errored"`
	// Untested counts the requests never started, the withdrawn ones, and the
	// declined and errored acts.
	Untested int    `yaml:"untested"`
	Prose    string `yaml:"prose,omitempty"`
}

// Encode validates rec under [DefaultLimits] and returns it as report.yaml.
// The result is one [Read] accepts.
func Encode(rec *Record) ([]byte, error) {
	lim := DefaultLimits()
	if err := rec.validate(lim); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(rec); err != nil {
		return nil, rejectf(ReasonInvalidRecord, RecordPath, "encoding: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, rejectf(ReasonInvalidRecord, RecordPath, "encoding: %w", err)
	}
	// The per-field caps together allow more than the record cap.
	if n := int64(b.Len()); n > lim.MaxRecordBytes {
		return nil, rejectf(ReasonEntryTooLarge, RecordPath, "record encodes to %d bytes, limit is %d", n, lim.MaxRecordBytes)
	}
	// The encoder can choose YAML the reader refuses; never hand that out.
	if _, err := decodeRecord(b.Bytes(), lim); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// validate enforces every rule on a decoded record that YAML cannot.
func (r *Record) validate(lim Limits) error {
	if r.Format != Format {
		return rejectf(ReasonUnknownFormat, RecordPath, "format %q, want %q", r.Format, Format)
	}
	v := &validator{lim: lim}
	r.Assessment.validate(v)
	r.Hunt.validate(v)
	sources := make(map[string]struct{}, len(r.Hunt.Sources))
	for i := range r.Hunt.Sources {
		sources[SourceName(i)] = struct{}{}
	}
	ids := make(map[string]struct{}, len(r.Found.Findings)+len(r.Explored.Closed))
	v.prose("found.prose", r.Found.Prose)
	v.count("found.findings", len(r.Found.Findings), lim.MaxFindings)
	v.omitted("found.findings_omitted", r.Found.FindingsOmitted, len(r.Found.Findings), lim.MaxFindings)
	for i := range r.Found.Findings {
		r.Found.Findings[i].validate(v, fmt.Sprintf("found.findings[%d]", i), ids, sources)
	}
	a := r.Explored.Acts
	for _, n := range []int{a.Explored, a.Declined, a.Idle, a.Errored, a.Stopped, a.Cut} {
		v.nonNegative("explored.acts", n)
	}
	v.count("explored.closed", len(r.Explored.Closed), lim.MaxClosed)
	v.omitted("explored.closed_omitted", r.Explored.ClosedOmitted, len(r.Explored.Closed), lim.MaxClosed)
	for i, c := range r.Explored.Closed {
		f := fmt.Sprintf("explored.closed[%d]", i)
		v.id(f+".id", c.ID, ids)
		v.text(f+".summary", c.Summary)
		if c.Status != ClosedClaimed && c.Status != ClosedRefuted {
			v.failf("%s.status: %q is not %q or %q", f, c.Status, ClosedClaimed, ClosedRefuted)
		}
	}
	v.prose("explored.prose", r.Explored.Prose)
	// Only a not-viable assessment ends a hunt before the scan.
	notViable := r.Assessment.Verdict == VerdictNotViable
	if notViable != (r.Hunt.Status == StatusNotViable) {
		v.failf("hunt.status: %q with assessment verdict %q", r.Hunt.Status, r.Assessment.Verdict)
	}
	if notViable && len(r.Found.Findings)+len(r.Explored.Closed) > 0 {
		v.failf("found: a not-viable hunt has findings")
	}
	l := r.Limits
	// A not-viable hunt skips phases 1 to 3, so it runs no act.
	if notViable && (a != ActCounts{} || l.Declined != 0 || l.Errored != 0 || l.Untested != 0) {
		v.failf("explored: a not-viable hunt has act or limit counts")
	}
	for _, n := range []int{l.Declined, l.Errored, l.Untested} {
		v.nonNegative("limits", n)
	}
	v.prose("limits.prose", l.Prose)
	return v.err
}

func (a *Assessment) validate(v *validator) {
	switch a.Verdict {
	case "":
		if a.Summary != "" || len(a.Missing)+len(a.Assumptions)+len(a.Answers) > 0 {
			v.failf("assessment: no verdict, but the assessment is not empty")
		}
		return
	case VerdictViable, VerdictViableWithAssumptions, VerdictNeedsInput, VerdictNotViable:
	default:
		v.failf("assessment.verdict: unknown verdict %q", a.Verdict)
	}
	v.text("assessment.summary", a.Summary)
	v.count("assessment.missing", len(a.Missing), v.lim.MaxGaps)
	for i, g := range a.Missing {
		f := fmt.Sprintf("assessment.missing[%d]", i)
		v.token(f+".category", g.Category)
		if g.Impact != ImpactBlocker && g.Impact != ImpactDegrades {
			v.failf("%s.impact: %q is not %q or %q", f, g.Impact, ImpactBlocker, ImpactDegrades)
		}
		v.text(f+".detail", g.Detail)
	}
	v.count("assessment.assumptions", len(a.Assumptions), v.lim.MaxAssumptions)
	for i, s := range a.Assumptions {
		f := fmt.Sprintf("assessment.assumptions[%d]", i)
		v.token(f+".category", s.Category)
		v.text(f+".statement", s.Statement)
		v.text(f+".basis", s.Basis)
	}
	v.count("assessment.answers", len(a.Answers), v.lim.MaxAnswers)
	for i, s := range a.Answers {
		f := fmt.Sprintf("assessment.answers[%d]", i)
		v.text(f+".question", s.Question)
		v.text(f+".answer", s.Answer)
		if s.By != AnsweredByCustomer && s.By != AnsweredByDefault {
			v.failf("%s.by: %q is not %q or %q", f, s.By, AnsweredByCustomer, AnsweredByDefault)
		}
	}
}

func (h *HuntSummary) validate(v *validator) {
	switch h.Status {
	case StatusRootEnded, StatusDeadline, StatusModelDeclined, StatusNotViable:
	default:
		v.failf("hunt.status: unknown status %q", h.Status)
	}
	if len(h.Sources) == 0 {
		v.failf("hunt.sources: at least one source is required")
	}
	v.count("hunt.sources", len(h.Sources), v.lim.MaxSources)
	for i, s := range h.Sources {
		s.validate(v, fmt.Sprintf("hunt.sources[%d]", i))
	}
	if h.Started.IsZero() || h.Ended.IsZero() {
		v.failf("hunt: started and ended are required")
	} else if h.Ended.Before(h.Started) {
		v.failf("hunt: ended before it started")
	}
}

func (s *Source) validate(v *validator, field string) {
	if !isHex(s.TreeSHA256, 64) {
		v.failf("%s.tree_sha256: not 64 lowercase hex characters", field)
	}
	if s.Commit == "" {
		if s.Dirty || s.IncludeIgnored {
			v.failf("%s: dirty or include_ignored set without a commit", field)
		}
	} else if !isHex(s.Commit, 40) {
		v.failf("%s.commit: not 40 lowercase hex characters", field)
	}
	v.nonNegative(field+".files", s.Files)
	if s.Bytes < 0 {
		v.failf("%s.bytes: negative", field)
	}
}

func (f *Finding) validate(v *validator, field string, ids, sources map[string]struct{}) {
	v.id(field+".id", f.ID, ids)
	v.text(field+".precondition", f.Precondition)
	v.text(field+".postcondition", f.Postcondition)
	v.text(field+".summary", f.Summary)
	if l := f.Location; l != nil {
		if _, ok := sources[l.Source]; !ok {
			v.failf("%s.location.source: %q names no source", field, l.Source)
		}
		v.path(field+".location.path", l.Path)
		if why := unsafePath(l.Path, strictBytes); why != "" {
			v.failf("%s.location.path: %s", field, why)
		}
		if l.StartLine < 0 || l.EndLine < l.StartLine || (l.StartLine == 0) != (l.EndLine == 0) {
			v.failf("%s.location: not a path with an optional line range", field)
		}
	}
	v.text(field+".cause", f.Cause)
	v.text(field+".known_advisory", f.KnownAdvisory)
	v.nonNegative(field+".trials", f.Trials)
	for kind, s := range f.scripts() {
		sf := field + "." + kind
		if want := ScriptEntry(f.ID, kind); s.Entry != want {
			v.failf("%s.entry: %q, want %q", sf, s.Entry, want)
		}
		v.path(sf+".path", s.Path)
		if s.Path != "" {
			v.under(sf+".path", s.Path, "/workspace/")
		}
		if !isHex(s.SHA256, 64) {
			v.failf("%s.sha256: not 64 lowercase hex characters", sf)
		}
	}
	v.count(field+".helpers", len(f.Helpers), v.lim.MaxHelpers)
	v.omitted(field+".helpers_omitted", f.HelpersOmitted, len(f.Helpers), v.lim.MaxHelpers)
	for i, h := range f.Helpers {
		hf := fmt.Sprintf("%s.helpers[%d]", field, i)
		v.path(hf, h)
		v.under(hf, strings.TrimSuffix(h, "/"), "/workspace/lab/")
	}
	v.text(field+".lab_warning", f.LabWarning)
	v.prose(field+".prose", f.Prose)
}

// scripts yields the finding's scripts by kind, replay first.
func (f *Finding) scripts() iter.Seq2[string, Script] {
	return func(yield func(string, Script) bool) {
		_ = yield(ScriptReplay, f.Replay) && yield(ScriptOracle, f.Oracle)
	}
}

// validator keeps the first rule a record breaks.
type validator struct {
	lim Limits
	err error
}

func (v *validator) failf(format string, args ...any) {
	if v.err == nil {
		v.err = rejectf(ReasonInvalidRecord, RecordPath, format, args...)
	}
}

func (v *validator) limitf(format string, args ...any) {
	if v.err == nil {
		v.err = rejectf(ReasonFieldTooLarge, RecordPath, format, args...)
	}
}

func (v *validator) str(field, s string, limit int) {
	switch {
	case len(s) > limit:
		v.limitf("%s: %d bytes, limit is %d", field, len(s), limit)
	case !utf8.ValidString(s):
		v.failf("%s: not valid UTF-8", field)
	}
}

func (v *validator) text(field, s string)  { v.str(field, s, v.lim.MaxTextBytes) }
func (v *validator) prose(field, s string) { v.str(field, s, v.lim.MaxProseBytes) }
func (v *validator) path(field, s string)  { v.str(field, s, v.lim.MaxPathBytes) }

// under checks that p is root followed by a clean relative path. It takes
// ':' and '\' because these paths are display-only: no reader creates a file
// from them.
func (v *validator) under(field, p, root string) {
	rel, ok := strings.CutPrefix(p, root)
	if !ok {
		v.failf("%s: %q is not under %s", field, p, root)
	} else if why := unsafePath(rel, ""); why != "" {
		v.failf("%s: %s", field, why)
	}
}

func (v *validator) count(field string, n, limit int) {
	if n > limit {
		v.limitf("%s: %d items, limit is %d", field, n, limit)
	}
}

// omitted checks a count of list items left out: only a list full at its
// cap leaves any out.
func (v *validator) omitted(field string, n, length, limit int) {
	switch {
	case n < 0:
		v.failf("%s: negative count", field)
	case n > v.lim.MaxOmitted:
		v.limitf("%s: %d, limit is %d", field, n, v.lim.MaxOmitted)
	case n > 0 && length != limit:
		v.failf("%s: %d omitted from a list of %d, which is not full at %d", field, n, length, limit)
	}
}

func (v *validator) nonNegative(field string, n int) {
	if n < 0 {
		v.failf("%s: negative count", field)
	}
}

// token is a lowercase identifier such as a status or a category.
func (v *validator) token(field, s string) {
	if s == "" || len(s) > 64 {
		v.failf("%s: not a token of 1 to 64 bytes", field)
		return
	}
	for _, c := range []byte(s) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			v.failf("%s: %q is not a lowercase token", field, s)
			return
		}
	}
}

// id checks a finding ID and that no other finding in the record has it.
func (v *validator) id(field, id string, seen map[string]struct{}) {
	if !isHex(id, 32) {
		v.failf("%s: not 32 lowercase hex characters", field)
		return
	}
	if _, dup := seen[id]; dup {
		v.failf("%s: finding %s appears twice", field, id)
	}
	seen[id] = struct{}{}
}

func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range []byte(s) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
