/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

// Package report implements harness-report-v1alpha1, the customer report a
// harness hunt produces: one zip holding a YAML record, a Markdown render of
// it, each validated finding's scripts as raw entries, and, once an operator
// has reviewed the report, the findings register. It also reads the customer
// report package an operator releases.
//
// The pipeline builds the record with [Encode] and zips it, and an operator's
// tools and chainctl read the zip back through [Read]. Both ends link this
// package so the format's rules and its limits have one implementation.
//
// # The zip
//
// The entries are:
//
//   - [RecordPath], the [Record] as YAML. Required.
//   - [MarkdownPath], the render. Required.
//   - [ScriptEntry] of each validated finding's ID and [ScriptReplay] or
//     [ScriptOracle]: the bytes the host ran, not encoded, shaped or escaped.
//     The record names each one with the path it was staged at and its
//     SHA-256, which the reader checks.
//   - [RegisterPath] and [RegisterDataPath], which only the review step adds.
//     [RegisterDataPath] may appear only beside [RegisterPath].
//
// Any other entry is refused, and so is an entry named twice, an empty,
// absolute or non-clean name, a compression method other than store or
// deflate, an encrypted entry, a symlink, and a zip or entry comment. Every
// size is checked against [Limits] while the entry inflates, not taken from
// the zip's headers.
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
// # The customer package
//
// A customer report package is a second zip this package reads, with
// [ReadPackage] into a [Package]: the four files an operator reviews and
// releases. Its entries are exactly report.md, findings-register.md,
// findings.yaml and cvss-proposals.md, flat and in that order, each at most
// [Limits.MaxEntryBytes] inflated. Any other entry is refused, as is a
// missing, nested, repeated or reordered one, and a directory entry. The
// zip's layout and header values are the ones "The zip" pins above.
//
// # The record
//
// The record's field list is closed. [Record.Format] carries the version, and
// a reader refuses any other value with [ReasonUnknownFormat] before it
// decodes the rest, so a later version is never rendered partially. The YAML
// is decoded strictly: more bytes that can open a node than
// [Limits.MaxRecordIndicators], an unknown field, a missing required field, a
// scalar of the wrong YAML type (1.75 for a count, null for a flag), a
// duplicate key, an anchor, an alias, a merge key, an explicit tag or a second
// document is refused. Paths in the record are clean and hold no control
// characters: a location is relative to its source's root, a helper is under
// /workspace/lab/ and a script's staged path under /workspace/. Helpers and
// staged paths are display-only, and a reader never creates a file from them,
// so unlike entry names, which a reader may unpack, they may hold ':' and '\'.
// Locations stay strict because the bundle already refuses those bytes in
// source paths.
//
// A list cut at its cap in [Limits] carries the count it left out, such as
// [Found.FindingsOmitted]; a count beside a list shorter than its cap is
// refused. So the list caps are part of the format: changing one is a format
// change, since records written under the old cap would be refused.
//
// The record carries no severity, no run id and no hunt id. A location
// names one of the hunt's sources, and is pinned to that source's base commit
// only when [Source.Pinned] says so; otherwise it is a path in the tree the
// source's [Source.TreeSHA256] names.
//
// # Printing
//
// Paths, IDs, digests and tokens in a record hold no control characters,
// and paths no bidi controls either.
// Every other string field may, since a hunt's agent writes them: prose and
// text fields take any valid UTF-8. So may an [*Error]'s Entry and the error
// it wraps. Escape them before they reach a terminal or a log; [Error.Error]
// escapes its own message.
package report
