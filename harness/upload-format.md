# Harness upload formats

This document specifies the bytes a client sends through the harness
Uploads v1alpha2 API
([`uploads.proto`](../proto/chainguard/platform/harness/v1alpha2/uploads.proto)):
the source bundle, the stream envelope that seals it, and the four numbers
`CreateUpload` and `CompleteUpload` take. It is written for clients that
don't use Go. The API calls themselves (`GetOrgPublicKey`, `CreateUpload`,
`WriteUpload`, `CompleteUpload`) are documented in `uploads.proto` and the
published OpenAPI spec.

The reference implementation is two Go packages in this SDK:
[`harness/bundle`](bundle) for the bundle and [`uploads`](../uploads) for
the envelope. The [conformance vectors](#5-conformance) were generated from
that code, and a test checks them against it. If this document and the
vectors ever disagree, the vectors are what the code does.

MUST, MUST NOT, SHOULD and MAY are used as in RFC 2119. "Writer" means
your client. "Reader" means the code Harness runs over what you upload.

## 1. Overview

```
source tree
  └─ pack ──────────► bundle: one zstd frame or gzip member holding a tar,  (§2)
                        manifest first
                        ├─ bundle_size    = length of the bundle             (§2.10)
                        └─ bundle_sha256  = "sha256:" + hex SHA-256          (§2.10)
GetOrgPublicKey ────► RSA-3072 key, algorithm, key_version
  envelope_size = SealedSize(key, bundle_size)                               (§3.6)
  CreateUpload(envelope_size, bundle_size, bundle_sha256)
  seal the bundle ──► envelope: header + AES-256-GCM chunks                  (§3)
                        ├─ sent in order as WriteUpload parts
                        └─ envelope_crc32c = CRC-32C of every envelope byte  (§3.7)
  CompleteUpload(envelope_crc32c)
```

The server stores only the envelope, and it checks only the envelope's size
and CRC-32C. Everything else is checked after decryption, when a hunt starts.
An invalid bundle uploads without error, then the upload is rejected
(`UploadRejectionReason`), so test your packer against §2 and the
vectors before you upload.

## 2. Bundle format `harness-source-v1alpha1`

### 2.1 Layers

A bundle is exactly one [zstd](https://www.rfc-editor.org/rfc/rfc8878) frame
or one [gzip](https://www.rfc-editor.org/rfc/rfc1952) member. It decompresses
to one POSIX tar archive. The archive's first entry is
a JSON manifest, and every entry after it is a file, directory or symlink
from the source tree.

### 2.2 Compression

Readers tell the codec by the bundle's first bytes: `28 b5 2f fd` is zstd,
`1f 8b` is gzip, and anything else is rejected. Nothing else declares it.
Writers MAY use either; `bundle.Writer` writes zstd.

zstd:

- The bundle MUST be exactly one standard zstd frame (magic `28 b5 2f fd`),
  starting at byte 0. Readers reject a skippable frame anywhere
  (magic `0x184D2A50`–`0x184D2A5F`), a second frame, and any byte after the
  frame.
- The frame's window size MUST NOT exceed 64 MiB (2^26 bytes). Reference zstd
  levels 1–19 without long-distance matching stay under it. `--long` and the
  `--ultra` levels 20–22 can go over it.
- The content checksum and the frame content size are optional. Any
  compression level is fine.

gzip:

- The bundle MUST be exactly one gzip member (magic `1f 8b`), starting at
  byte 0, with compression method 8 (deflate). Readers reject a second
  member and any byte after the member, and check its CRC-32 and ISIZE.
- The header's FLG byte MUST be zero. Readers reject FTEXT, FHCRC, FEXTRA,
  FNAME, FCOMMENT and the reserved bits: the optional fields carry bytes no
  entry declares and `tree_sha256` doesn't cover. Command-line `gzip` sets
  FNAME unless given `-n`.
- MTIME, XFL and OS aren't checked. Any compression level is fine.

With either codec, the compressed bytes aren't pinned: two correct writers
can produce different bundles for the same tree.

### 2.3 Tar framing

- Use ustar headers (magic `ustar\0`, version `00`), with PAX extended headers
  (typeflag `x`) where needed. Readers reject GNU headers (magic
  `ustar  \0`, which is what GNU tar writes by default), v7 headers, GNU
  long-name (`L`/`K`) and sparse entries, and PAX global headers (`g`).
- A name that isn't ASCII goes in a PAX `path` record. An ASCII name longer
  than 100 bytes goes in the ustar prefix/name split when it fits (prefix up
  to 155 bytes, name up to 100), and in a PAX `path` record otherwise. A
  header that already needs a PAX record carries a long name there too, not
  in the split. A link target longer than 100 bytes, or not ASCII, goes in a
  PAX `linkpath` record. That is what the Go writer does.
- A regular file of 8 GiB (8589934592 bytes) or more has a size the ustar
  header can't hold, so it carries a PAX `size` record. The record is canonical
  decimal, with no sign and no leading zero. Readers reject a `size` record on
  any other entry, on a smaller file, or in any other spelling. That is also
  what the Go writer does.
- Readers reject every other PAX record: `mtime`, `atime`, `ctime`, `uid`,
  `gid`, `uname`, `gname`, `comment`, `SCHILY.*`, `LIBARCHIVE.*` and the rest.
- Every header MUST have these values:

  | Field | Value |
  |---|---|
  | `mode` | `0644` or `0755` for a file, `0755` for a directory, `0777` for a symlink, written as permission bits only with no file-type bits |
  | `uid`, `gid` | `0` |
  | `uname`, `gname` | empty |
  | `mtime` | `0`, the Unix epoch |
  | `devmajor`, `devminor` | `0` |
  | `size` | the content length for a file, `0` for anything else |
  | `linkname` | the target for a symlink, empty for anything else |
  | `typeflag` | `0` file, `5` directory, `2` symlink |

  Any other typeflag is rejected, including hardlinks (`1`), devices
  (`3`, `4`), FIFOs (`6`) and contiguous files (`7`).
- A directory's tar name ends in exactly one `/`. That slash isn't part of
  the entry's path (§2.5).
- The archive MUST end with the end-of-archive marker: two 512-byte blocks of
  zeros. Up to 32768 more bytes MAY follow it, and every one of them MUST be
  zero. That allowance covers writers that pad to a 10240-byte record, as
  GNU tar and Python's `tarfile` do. The Go writer adds no padding.

Python's `tarfile` with `format=tarfile.PAX_FORMAT` produces accepted
archives. Set `mtime` to the integer `0`: a float makes `tarfile` add an
`mtime` PAX record, which readers reject.

### 2.4 Entry order

1. The first entry MUST be the manifest (§2.6): name
   `.chainguard-harness/manifest.json`, typeflag `0`, mode `0644`, no link
   target, at most 65536 bytes.
2. Every later entry MUST be in strictly ascending order of its path (§2.5),
   comparing paths as unsigned bytes of their UTF-8 encoding. Equal paths
   are rejected as duplicates.

The sort key is the path, not the tar name. A directory sorts without its
trailing slash, so `cmd`, `cmd.go` and `cmd/main.go` appear in that order,
even though the tar name of the first one is `cmd/`.

Directory entries are optional: an entry's parent directories are implied by
its path. A writer MAY declare a directory, for example an empty one.

A writer MUST NOT upload a bundle with no entries besides the manifest:
there is no source to hunt through. `bundle.Validate` accepts such a bundle
(the `tree_hash_edge_cases` vector, §5), so a bundle that passes a reader can
still break this rule. A writer SHOULD NOT upload a bundle with no file
entries either.

### 2.5 Paths

A path is the entry's name relative to the bundle root, separated by `/`, with
no trailing slash. Every entry path MUST satisfy all of these rules:

- It is 1 to 4096 bytes long and has at most 64 segments.
- It is valid UTF-8 and contains no NUL and no `\`.
- It doesn't start with `/`, and doesn't start with an ASCII letter followed
  by `:` (a Windows drive prefix).
- It has no empty segment, no `.` segment and no `..` segment.
- No segment ends in a space or `.`, and no segment contains `:`.
- No segment is a Windows device name. The test takes the segment's text
  before its first `.` and lowercases it one code point at a time with the
  Unicode simple lowercase mapping (Go's `unicode.ToLower`). It compares the
  result with `con`, `prn`, `aux`, `nul`, `conin$`, `conout$`,
  `com1`–`com9`, `com¹`, `com²`, `com³`, `lpt1`–`lpt9`, `lpt¹`, `lpt²` and
  `lpt³`. So `nul.txt`, `Aux.c` and `CONİN$` are rejected. The simple
  mapping turns U+0130 `İ` into `i`. Python's `str.lower()` and Java's
  `String.toLowerCase()` use the full mapping, which turns it into `i`
  followed by U+0307, so they miss `CONİN$`.

Reserved paths. The manifest's directory is `.chainguard-harness`. If a
path's first segment folds (§2.7) to `.chainguard-harness`, then:

- the first segment MUST be spelled exactly `.chainguard-harness`;
- if the path has only that one segment, the entry MUST be a directory;
- the second segment MUST NOT fold to `manifest.json`.

So a tree may keep other files in `.chainguard-harness/`, but it may not
contain the manifest itself or anything that aliases it.

A file's mode is `0755` if any execute bit was set on the source file, and
`0644` otherwise. Nothing else about the source mode is carried.

### 2.6 Manifest

The manifest is one UTF-8 JSON object, optionally followed by whitespace.
Formatting is not significant: the Go writer indents with two spaces and ends
with a newline. Writers MUST use exactly these lowercase keys, MUST NOT add
other keys, and MUST NOT repeat a key.

| Key | Type | Value |
|---|---|---|
| `format` | string | `"harness-source-v1alpha1"` |
| `kind` | string | `"git"` for a git checkout, `"folder"` for a directory, `"files"` for a list of files. `"source"` is reserved and rejected. |
| `commit` | string | For `git`, the 40-digit lowercase hex commit the tree was packed against. For other kinds, omit it or set it to `""`. |
| `dirty` | bool | For `git`, whether the working tree differed from `commit`. MUST be `false` for other kinds. |
| `include_ignored` | bool | For `git`, whether files the ignore rules exclude were packed. MUST be `false` for other kinds. |
| `files` | integer | The number of file entries, not counting the manifest. |
| `bytes` | integer | The sum of those files' sizes. |
| `tree_sha256` | string | 64 lowercase hex digits (§2.9). |
| `client` | string | 1 to 64 printable ASCII characters (`0x20`–`0x7E`) naming the packer, for example `"acme-uploader 1.4.0"`. |

Writers MUST emit every key in the table, except `commit` for kinds other
than `git`. For those, writers MAY omit `commit` or set it to `""`. The Go
writer omits it.
The manifest carries no other metadata: no URLs, remotes, authors or local
paths.

### 2.7 Folding and tree-wide rules

Windows and macOS treat names as equal when they differ only in case or
Unicode normalization. To avoid ambiguous trees, readers compare paths
under a fold:

> **fold(p)**: normalize `p` to Unicode Normalization Form D (NFD, canonical
> decomposition). Then replace each code point with the smallest code point
> that Unicode simple case folding treats as equivalent to it. Go's
> `unicode.SimpleFold` enumerates each set of equivalents, for example
> `{K, k, U+212A}` and `{Σ, σ, ς}`.

Readers enforce three rules over the whole tree:

1. No two entries have paths that fold to the same string. This covers exact
   duplicates, `A.txt` with `a.txt`, and `café` composed (Normalization Form C,
   NFC) with `café` decomposed (NFD).
2. Every ancestor of every entry is a directory. Readers reject a file or
   symlink whose folded path equals the folded path of another entry's
   ancestor, such as file `a` together with `a/b`, or file `A` with `a/b`.
3. Each directory has one spelling. Two directories, declared or implied,
   whose paths fold equal MUST be byte-identical. For example, `Src/a` and
   `src/b` can't appear together.

A writer MAY use a collision check that treats more paths as equivalent than
fold does. Such a check may drop entries Harness would accept. If the
writer's Unicode tables are at least as new as the reader's, applying NFD,
then full case folding, then NFD again catches every collision fold catches.
In Python:

```python
unicodedata.normalize("NFD", unicodedata.normalize("NFD", s).casefold())
```

The Go reader uses Unicode 17.0. Python 3.14 uses Unicode 16.0, which leaves
some case pairs unassigned, for example U+A7CE and U+A7CF, so it keeps them
apart while fold merges them. A writer with older tables SHOULD drop paths
that contain code points its tables leave unassigned (in Python,
`unicodedata.category(c) == "Cn"`).

### 2.8 Symlinks

A symlink's target MUST satisfy every one of these rules:

- It is 1 to 4096 bytes long and has at most 64 `/`-separated segments.
- It is valid UTF-8 and contains no NUL and no `\`.
- It doesn't start with `/` and has no Windows drive prefix.
- Every segment other than `.` and `..` satisfies the per-segment rules in
  §2.5: no trailing space or `.`, no `:`, no device name. Empty segments are
  allowed in a target.
- Lexical containment: the target joined to the link's parent directory, then
  cleaned the way POSIX cleans paths, MUST NOT be `..` and MUST NOT start
  with `../`.

The whole chain is resolved too, because a link may point through another
link. Readers resolve every symlink entry's own path, using every symlink in
the bundle including ones later in the archive. This is the algorithm, with
`symlinks` mapping each symlink entry's folded path to its target:

```
resolve(link_path):
    pending = split(link_path, "/")
    stack   = []                      # folded components
    hops    = 0
    while pending is not empty:
        part = pending.pop_front()
        if part == "" or part == ".": continue
        if part == "..":
            if stack is empty: reject   # escapes the tree
            stack.pop(); continue
        stack.push(fold(part))
        key = join(stack, "/")
        if key in symlinks:
            hops += 1
            if hops > 40: reject        # chain too long, or a cycle
            stack.pop()
            pending = split(symlinks[key], "/") + pending
    final = join(stack, "/")
    if final == fold(".chainguard-harness")
       or final == fold(".chainguard-harness/manifest.json")
       or final starts with fold(".chainguard-harness/manifest.json") + "/":
        reject                          # reaches the manifest once extracted
```

A target that names nothing in the bundle is allowed.

### 2.9 `tree_sha256`

`tree_sha256` is the lowercase hex SHA-256 of this byte string:

```
field("harness-source-v1alpha1-tree") || record(e1) || record(e2) || ...

record(e) = field(path) || field(mode) || field(type) || field(payload)
field(s)  = decimal(len(s)) || ":" || s || "\n"
```

- The records cover every entry except the manifest, in archive order (§2.4).
- `decimal(len(s))` is the byte length of `s` in ASCII digits, with no sign
  and no leading zeros (`0` for an empty `s`). It counts UTF-8 bytes, not
  characters: `café/naïve.txt` is `16`. `s` is copied verbatim, including
  any `:` or newline of its own.
- `path` is the entry path, with no trailing slash.
- `mode` is four octal digits: `0644`, `0755` or `0777`.
- `type` is `file`, `dir` or `symlink`.
- `payload` depends on the type:
  - file: the lowercase hex SHA-256 of its content;
  - directory: the empty string;
  - symlink: its target exactly as stored in the tar.

A tree with no entries hashes the first field alone, though such a bundle
can't be uploaded (§2.4). Each golden vector gives a complete input under
`tree_hash_input`. The first begins like this:

```
28:harness-source-v1alpha1-tree
9:README.md
4:0644
4:file
64:bc70e26f40b8816eb177813dda1f5f529a27a4641d45aa19cae2348a8c6a5fe9
3:cmd
4:0755
3:dir
0:
```

### 2.10 Limits, `bundle_size` and `bundle_sha256`

| Limit | Value |
|---|---|
| Compressed bundle | 15 GiB (16106127360 bytes) |
| Decompressed tar stream, counting headers, padding and trailing zeros | 15 GiB |
| One file | 15 GiB (16106127360 bytes) |
| Entries, counting the manifest | 250000 |
| Path or link target | 4096 bytes, 64 segments |
| Manifest | 65536 bytes |
| Zero padding after the end-of-archive marker | 32768 bytes |
| Symlink hops in one resolution | 40 |
| zstd window | 64 MiB |
| Compression ratio | decompressed ≤ 100 × compressed |

Every limit but the zstd window applies to both codecs.

These are the format's limits, which readers enforce. The hunt service
currently admits a bundle of at most 5 GiB compressed, 5 GiB decompressed and
256 MiB per file, and Chainguard's own tools pack within those limits, so
readers built before these limits were raised can read every bundle it admits.

Readers check the ratio continuously as they read, but only once more than
8 MiB (8388608 bytes) has been decompressed. A tree whose start is extremely
compressible, such as thousands of empty files, can therefore fail even
though the bundle as a whole stays under 100:1. Ordinary source compresses
far less than that.

`bundle_size` is the length in bytes of the compressed bundle: the exact
bytes you seal. `bundle_sha256` is `"sha256:"` followed by the lowercase hex
SHA-256 of those same bytes. The server stores both as claims, and they are
checked after decryption.

## 3. Stream envelope v2

The envelope seals the bundle to the organization's harness key: a fresh
AES-256 key encrypts the bundle in AES-GCM chunks, and the org's RSA key
wraps that AES key in the header.

### 3.1 The organization key

`GetOrgPublicKey` returns three values:

- `pem`: a PEM `PUBLIC KEY` block, the DER `SubjectPublicKeyInfo` of an
  RSA key. The writer MUST reject a key that isn't RSA. The Go client also
  requires a modulus of exactly 3072 bits.
- `algorithm`: the writer MUST refuse to seal unless it is exactly
  `RSA_DECRYPT_OAEP_3072_SHA256`.
- `key_version`: a decimal string. It MUST be a positive integer that fits in
  64 unsigned bits and has no leading zeros. It is written into the header.

### 3.2 Sealing

1. Generate the data encryption key (DEK): 32 bytes from a cryptographically
   secure random generator. Generate a new DEK for every envelope.
2. Wrap the DEK with RSAES-OAEP (RFC 8017), using SHA-256 as the hash,
   MGF1 with SHA-256, and an empty label. The result is exactly one modulus
   wide: 384 bytes for RSA-3072.
   - Java: `Cipher.getInstance("RSA/ECB/OAEPPadding")`, initialized with
     `new OAEPParameterSpec("SHA-256", "MGF1", MGF1ParameterSpec.SHA256, PSource.PSpecified.DEFAULT)`.
     Pass the spec explicitly. Without it, SunJCE's
     `OAEPWithSHA-256AndMGF1Padding` uses MGF1 with SHA-1.
   - Python `cryptography`:
     `padding.OAEP(mgf=padding.MGF1(hashes.SHA256()), algorithm=hashes.SHA256(), label=None)`.
3. Generate the nonce prefix: 7 random bytes.
4. Write the header (§3.3).
5. Write the chunks (§3.4).

### 3.3 Header

Integers are unsigned and big-endian.

| Offset | Size | Field | Value |
|---|---|---|---|
| 0 | 4 | magic | `43 47 55 53`, ASCII `CGUS` |
| 4 | 1 | version | `02` |
| 5 | 7 | nonce prefix | from §3.2 step 3 |
| 12 | 4 | chunk size | MUST be `00 10 00 00` (1048576) |
| 16 | 8 | key version | `key_version` from §3.1, at least 1 |
| 24 | 2 | wrapped key length | `W`, from 1 to 2048. It is 384 for RSA-3072. |
| 26 | `W` | wrapped key | from §3.2 step 2 |

The header is `26 + W` bytes long: 410 bytes for RSA-3072. The whole header,
including the wrapped key, is the additional authenticated data for every
chunk.

### 3.4 Chunks

Let `P` be the bundle, `n = len(P)` and `C = 1048576`.

- The number of chunks is `N = max(1, ceil(n / C))`.
- Chunk `i`, counting from 0, is `P[i*C : min((i+1)*C, n)]`. Every chunk but
  the last is exactly `C` bytes. The last chunk is 1 to `C` bytes long, and
  is empty only when `n = 0`.
- When `n` is a positive multiple of `C`, the last chunk is a full chunk.
  No empty chunk follows it.
- The nonce for chunk `i` is 12 bytes: the 7-byte nonce prefix, then `i` as
  a 4-byte big-endian integer, then one flag byte. The flag is `01` for the
  last chunk (`i = N - 1`) and `00` for every other chunk.
- Chunk `i` is sealed with AES-256-GCM: key the DEK, the nonce above, the
  header as additional authenticated data, and a 16-byte tag. Its output is
  the ciphertext followed by the tag, `len(chunk) + 16` bytes.
- There are at most 2^32 chunks.

The envelope is the header followed by every sealed chunk in order, with
nothing between them.

In Java, use `AES/GCM/NoPadding` with `GCMParameterSpec(128, nonce)` and call
`updateAAD(header)` before each chunk. In Python's `cryptography`, use
`AESGCM(dek).encrypt(nonce, chunk, header)`.

### 3.5 What readers reject

The envelope contains no per-chunk length fields. Readers consume sealed
chunks of `C + 16` bytes. A shorter sealed chunk is the last one, and a full
sealed chunk is the last one only if nothing follows it. Readers reject:

- a wrong magic or a version other than 2;
- a key version of 0;
- a wrapped key length of 0 or more than 2048;
- a header cut short;
- any chunk that fails authentication;
- reordered, missing or extra chunks, including a stream with no last
  chunk and a stream with bytes after its last chunk.

Implementation note, not a guarantee: the Go reader frames by the header's
chunk size and accepts 1 to 16 MiB, which the `test_only` and chunk-size
reject vectors (§5) rely on. A writer MUST use 1048576, because
`envelope_size` (§3.6) assumes it.

### 3.6 `envelope_size`

```
envelope_size = 26 + W + n + 16 * N
N             = max(1, ceil(n / 1048576))
```

where `W` is the RSA modulus length in bytes and `n` is `bundle_size`. For
RSA-3072:

```
envelope_size = 410 + n + 16 * max(1, ceil(n / 1048576))
```

Worked example: `n = 56951760`. `56951760 = 54 × 1048576 + 328656`, so
`N = 55`, and `envelope_size = 410 + 56951760 + 880 = 56953050`.

| `n` | `envelope_size` (RSA-3072) |
|---|---|
| 0 | 426 |
| 1 | 427 |
| 1048575 | 1049001 |
| 1048576 | 1049002 |
| 1048577 | 1049019 |
| 2097152 | 2097594 |

`CreateUpload` takes this value before sealing starts, and `WriteUpload`
refuses any byte past it, so compute it from the formula, not by measuring.
The Go function is `uploads.SealedSize`.

### 3.7 `envelope_crc32c`

`envelope_crc32c` is the CRC-32C of every envelope byte, header included,
in the order the bytes are sent. This is the Castagnoli CRC, the one iSCSI
and Cloud Storage use: polynomial `0x1EDC6F41` (`0x82F63B78` reflected),
initial value `0xFFFFFFFF`, final XOR `0xFFFFFFFF`. The check value for the
ASCII string `123456789` is `0xE3069283`.

Send it as an unsigned integer from 0 to 4294967295. Never send a negative,
signed reading of it: the server rejects values outside that range. The field
is an `int64`, so in JSON it is a decimal string, for example
`"envelopeCrc32c": "3808858755"`. It is not the base64 big-endian form Cloud
Storage displays. Java has `java.util.zip.CRC32C`, whose `getValue()`
returns this value. Python's standard library has no CRC-32C, so use a CRC-32C
package.

The envelope is randomized: the DEK and nonce prefix are new every time, so
sealing the same bundle twice gives different bytes. Compute the CRC while
sealing, over the bytes you send. If a part has to be resent, resend the
bytes you kept; don't seal again.

### 3.8 Not this format

`uploads.SealEnvelope` and `OpenEnvelope` implement a different, older format,
a JSON envelope. Uploads v1alpha2 doesn't use it.

## 4. Implementation checklist

- Pack: the manifest first, then entries sorted by path bytes; normalized
  modes, zeroed metadata, ustar or PAX only; one zstd frame with a window of
  at most 64 MiB, or one gzip member with FLG zero.
- Hash: `bundle_size` and `bundle_sha256` over the compressed bytes.
- Fetch the key, check `algorithm`, and parse `key_version`.
- Compute `envelope_size` with §3.6 and call `CreateUpload`.
- Seal with a fresh DEK and nonce prefix, and keep a running CRC-32C over
  everything you emit.
- Send the parts, then call `CompleteUpload` with the unsigned CRC.

## 5. Conformance

There are two vector files. Each file's `description` field documents its
schema.

- [`uploads/testdata/stream-v2-vectors.json`](../uploads/testdata/stream-v2-vectors.json)
  - `stream_vectors`: the DEK, nonce prefix, chunk size, key version,
    wrapped key and plaintext, with the expected header, the envelope (as
    hex, or as a SHA-256 for the 1 MiB-chunk vectors), `envelope_size` and
    `envelope_crc32c`. The cases are an empty payload, one short chunk,
    several chunks, an exact multiple of the chunk size, a 384-byte wrapped
    key, and payloads of 1 MiB and 2 MiB + 1 byte.
  - The `three chunks` and `exact multiple of the chunk size` vectors are
    marked `test_only`. They use 16-byte chunks to stay short. They test a
    reader's chunk framing. No conforming writer emits them.
    A writer that hard-codes 1048576 can skip them, or check its chunking
    with the chunk size made injectable in a test.
  - `sealed_size_vectors`: the modulus length and plaintext length, with the
    expected `envelope_size`. The cases are 0, 1, `C - 1`, `C`, `C + 1`,
    `2C`, `3C + 5` and the worked example.
  - `reject_vectors`: envelopes a reader must refuse. They are built from
    the `three chunks` vector and carry its 16-byte chunk size, so they too
    are reader tests only.
  - `crc32c_check`: the CRC-32C check value.
- [`harness/bundle/testdata/bundle-vectors.json`](bundle/testdata/bundle-vectors.json)
  - `accept`: bundles a reader must accept. Two are golden bundles, packed
    by `bundle.Writer`, each with its manifest and its `tree_sha256` input.
    The first shows the ordering rule. The second has a non-ASCII path, a
    path over 100 bytes and a symlink target over 100 bytes, so it covers
    PAX `path` and `linkpath` records, the ustar prefix split, and byte
    counts in `field()`. A test re-packs both with `bundle.Writer` and
    checks the tar comes out byte for byte the same. Others cover a plain
    ustar archive with implied directories, record padding, a frame
    with no checksum, and the first golden bundle's tar as gzip, which the
    re-pack test checks too.
  - `tree_hash_edge_cases`: an empty tree, a manifest with no entries. It
    pins the `tree_sha256` of the first field alone. `bundle.Validate`
    accepts it, but a writer MUST NOT upload it (§2.4).
  - `reject`: bundles a reader must refuse, one rule broken in each, with the
    reason code the Go reader reports.

The wrapped keys in the vectors are opaque bytes, not real RSA-OAEP output.
RSA-OAEP is randomized, so no fixed vector can pin it, and none needs a
private key. A client should test the following:

1. **Sealing.** Make the random DEK, the nonce prefix and the RSA wrap
   injectable. Feed in each stream vector's values, and check that you
   produce its header and envelope bytes exactly, with the same size and
   CRC-32C. Skip the `test_only` vectors unless your chunk size is
   injectable too.
2. **Size.** Check that your `envelope_size` matches every sealed-size
   vector, and equals the length you actually seal.
3. **CRC-32C.** Check the check value, and check that your CRC is unsigned.
4. **RSA-OAEP.** Wrap a DEK under a 3072-bit key you generate, then unwrap it
   with OAEP, SHA-256 and MGF1-SHA-256, for example with
   `openssl pkeyutl -decrypt -pkeyopt rsa_padding_mode:oaep -pkeyopt rsa_oaep_md:sha256 -pkeyopt rsa_mgf1_md:sha256`.
   An MGF1-SHA-1 mismatch passes every other test and fails only after
   upload.
5. **Bundles.** Check your tree hash against each golden vector's
   `tree_hash_input` and manifest. If your client validates bundles before
   uploading, run the accept and reject vectors through it. If Go is
   available, `bundle.Validate` from this SDK checks a bundle against the
   reference reader, and `uploads.OpenStream` with your test private key
   opens an envelope.
