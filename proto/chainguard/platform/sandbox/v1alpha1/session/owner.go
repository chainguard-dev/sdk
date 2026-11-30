/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1

// AllOwners is the ListSessionsRequest.owner value that asks for every
// owner's sessions in the instance. An empty owner means the caller's own;
// AllOwners, like naming another owner, requires the list capability on the
// instance.
const AllOwners = "-"
