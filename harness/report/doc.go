/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

// Package report reads the customer report package a harness hunt delivers:
// one zip holding the four files an operator reviews and releases.
//
// The harness writes the package, and chainctl and an operator's tools read
// it back through [ReadPackage]. Both ends hold the zip to the rules below,
// so what one writes the other reads.
//
// # The package
//
// The entries are exactly report.md, findings-register.md, findings.yaml and
// cvss-proposals.md, flat and in that order, each at most
// [Limits.MaxEntryBytes] inflated. Any other entry is refused, as is a
// missing, nested, repeated or reordered one, and a directory entry. So is an
// empty, absolute or non-clean name, a compression method other than store
// or deflate, an encrypted entry, a symlink, and a zip or entry comment.
// Every size is checked against [Limits] while the entry inflates, not taken
// from the zip's headers.
//
// # The zip
//
// The zip's bytes are the ones Go's zip.Writer emits from CreateHeader for
// each entry with Modified set to 1980-01-01T00:00:00Z. The entries start at
// the first byte and run back to back, each a local header, its data and a
// signed data descriptor. The central directory follows, then the end record,
// which ends at the last byte. Each header field is one of three things:
//
//   - A field archive/zip reads: a name, a method, a CRC, a size or an offset.
//     The local header's and the descriptor's copies must equal the central
//     directory's, and the local header's CRC and sizes are zero.
//   - A field pinned to the value zip.Writer writes: version needed (20),
//     flags (data descriptor only), both DOS times, the extra field (exactly
//     the extended timestamp for that time), internal and external
//     attributes, the disk numbers, and the record counts and comment lengths.
//   - The central records' version made by. It is left unchecked because it
//     is the writer's own version, which a Go release may change.
//
// Each compressed stream must end exactly where its entry's data ends, and
// must inflate to the CRC and size the central directory names. The stream's
// encoding is not pinned: deflate leaves the encoder its choice of blocks and
// code tables, and those choices can carry bytes that inflate to nothing.
// Rezipping the entries with a known writer replaces both.
//
// # Printing
//
// The files are the operator's text and are returned as zipped, unchecked.
// An [*Error]'s Entry may be a name the zip chose, and its cause may quote
// one: escape them before they reach a terminal or a log. [Error.Error]
// escapes its own message.
package report
