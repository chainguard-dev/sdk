/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report

import (
	"io"
	"slices"
)

// packageFiles are a customer package's entries, in the order its writer
// zips them.
var packageFiles = []string{MarkdownPath, "findings-register.md", "findings.yaml", "cvss-proposals.md"}

// Package is a customer report package that passed every check: the four
// files an operator releases, read from a zip by [ReadPackage].
type Package struct {
	// Report is report.md, the report itself.
	Report []byte
	// Register is findings-register.md, the findings register.
	Register []byte
	// Findings is findings.yaml, the register's entries as data.
	Findings []byte
	// CVSSProposals is cvss-proposals.md, the proposed CVSS vectors.
	CVSSProposals []byte
}

// Files returns the package's files as flat entries named as in the zip, in
// zip order.
func (p *Package) Files() []Entry {
	return []Entry{
		{Name: packageFiles[0], Data: p.Report},
		{Name: packageFiles[1], Data: p.Register},
		{Name: packageFiles[2], Data: p.Findings},
		{Name: packageFiles[3], Data: p.CVSSProposals},
	}
}

// ReadPackage reads the customer package zip in r, size bytes long, under
// [DefaultLimits]. It returns an [*Error] for any zip that is not exactly the
// four package files, flat and in order, laid out as "The zip" requires.
func ReadPackage(r io.ReaderAt, size int64) (*Package, error) {
	return readPackage(r, size, DefaultLimits())
}

// readPackage is [ReadPackage] under lim, which only tests change.
func readPackage(r io.ReaderAt, size int64, lim Limits) (*Package, error) {
	zr, byName, err := openZip(r, size, lim)
	if err != nil {
		return nil, err
	}
	// Every name is checked before anything inflates.
	for _, f := range zr.File {
		if !slices.Contains(packageFiles, f.Name) {
			return nil, rejectf(ReasonUnexpectedEntry, f.Name, "a package holds only %q", packageFiles)
		}
	}
	for _, name := range packageFiles {
		if _, ok := byName[name]; !ok {
			return nil, rejectf(ReasonMissingEntry, name, "the package has no such entry")
		}
	}
	// With duplicates refused, the zip now holds exactly the four names.
	for i, f := range zr.File {
		if f.Name != packageFiles[i] {
			return nil, rejectf(ReasonMalformed, f.Name, "entries are not in the order %q", packageFiles)
		}
	}
	data := make([][]byte, len(packageFiles))
	var inflated int64
	for i, f := range zr.File {
		if data[i], err = inflate(f, lim.MaxEntryBytes, lim.MaxInflatedBytes-inflated); err != nil {
			return nil, err
		}
		inflated += int64(len(data[i]))
	}
	return &Package{Report: data[0], Register: data[1], Findings: data[2], CVSSProposals: data[3]}, nil
}
