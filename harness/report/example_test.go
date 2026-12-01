/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package report_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"time"

	"chainguard.dev/sdk/harness/report"
)

// A reader branches on the refusal's reason, never its message.
func ExampleRead() {
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	for name, data := range map[string]string{
		report.RecordPath:   "format: harness-report-v2\n",
		report.MarkdownPath: "# Report\n",
	} {
		// The reader takes only the headers the pipeline's writer emits.
		w, err := zw.CreateHeader(&zip.FileHeader{
			Name: name, Method: zip.Deflate, Modified: time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC),
		})
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	_, err := report.Read(bytes.NewReader(z.Bytes()), int64(z.Len()))
	if re, ok := errors.AsType[*report.Error](err); ok && re.Reason == report.ReasonUnknownFormat {
		fmt.Println("this chainctl does not know that report format")
	}
	// Output: this chainctl does not know that report format
}
