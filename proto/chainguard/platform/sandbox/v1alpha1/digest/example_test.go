/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package digestv1alpha1_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	digestv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/digest"
)

// ExampleDigest demonstrates the content address: the SHA-256 of the
// canonical bytes, paired with their size so a consumer can validate length
// before hashing.
func ExampleDigest() {
	content := []byte("canonical serialization")
	sum := sha256.Sum256(content)
	d := &digestv1alpha1.Digest{
		Hash:      hex.EncodeToString(sum[:]),
		SizeBytes: int64(len(content)),
	}
	fmt.Println(len(d.GetHash()))
	fmt.Println(d.GetSizeBytes())
	// Output:
	// 64
	// 23
}
