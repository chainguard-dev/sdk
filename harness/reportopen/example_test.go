/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package reportopen_test

import (
	"context"
	"fmt"
	"os"

	"chainguard.dev/sdk/auth"
	"chainguard.dev/sdk/harness/report"
	"chainguard.dev/sdk/harness/reportopen"
	harnesspb "chainguard.dev/sdk/proto/chainguard/platform/harness/v1alpha2"
	"chainguard.dev/sdk/proto/platform"
)

// ExampleDownload downloads and opens the report of a hunt with no pinned
// key, then writes its files to a directory.
func ExampleDownload() {
	ctx := context.Background()

	// An OIDC token for the Chainguard API, such as `chainctl auth token`
	// prints, or an assumed identity's.
	token := os.Getenv("CHAINGUARD_API_TOKEN")
	if token == "" {
		fmt.Println("set CHAINGUARD_API_TOKEN")
		return
	}
	clients, err := platform.NewPlatformClients(ctx, "https://console-api.enforce.dev", auth.NewFromToken(ctx, token, true))
	if err != nil {
		fmt.Println(err)
		return
	}
	defer clients.Close()
	reports := harnesspb.NewClientsFromConnection(clients.Connection()).Reports()

	// Download generates the one-time download key in memory and drops it
	// once the report is open. For a hunt that pinned a key, Fetch, then
	// Sealed.Open with the pinned key.
	r, err := reportopen.Download(ctx, reports, "your-org-id", "your-hunt-id")
	if err != nil {
		fmt.Println(err)
		return
	}
	files := []report.Entry{{Name: report.MarkdownPath, Data: r.Markdown}}
	if r.Package != nil {
		files = r.Package.Files()
	}

	// Mkdir fails if report exists, so every file is new and only its owner
	// can read it.
	if err := os.Mkdir("report", 0o700); err != nil {
		fmt.Println(err)
		return
	}
	// os.Root keeps each write inside the directory.
	root, err := os.OpenRoot("report")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer root.Close()
	for _, f := range files {
		if err := root.WriteFile(f.Name, f.Data, 0o600); err != nil {
			fmt.Println(err)
			return
		}
	}
}
