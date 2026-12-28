/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package v1alpha2

import (
	"google.golang.org/grpc"
)

// Clients groups the harness v1alpha2 service clients over one connection.
type Clients interface {
	Uploads() UploadsClient
	// Reports returns report parts of up to 8 MiB, above gRPC's 4 MiB default
	// receive limit: call GetReport with grpc.MaxCallRecvMsgSize, or dial with it.
	Reports() ReportsClient
	Hunts() HuntsClient
	SecurityReports() SecurityReportsClient
	SecurityPolicies() SecurityPoliciesClient
	SecurityFindings() SecurityFindingsClient

	Close() error
}

// NewClientsFromConnection builds the harness v1alpha2 clients over conn. The
// caller retains ownership of conn.
func NewClientsFromConnection(conn *grpc.ClientConn) Clients {
	return &clients{
		uploads:          NewUploadsClient(conn),
		reports:          NewReportsClient(conn),
		hunts:            NewHuntsClient(conn),
		securityReports:  NewSecurityReportsClient(conn),
		securityPolicies: NewSecurityPoliciesClient(conn),
		securityFindings: NewSecurityFindingsClient(conn),
		// conn is not set; this client struct does not own closing it.
	}
}

type clients struct {
	uploads          UploadsClient
	reports          ReportsClient
	hunts            HuntsClient
	securityReports  SecurityReportsClient
	securityPolicies SecurityPoliciesClient
	securityFindings SecurityFindingsClient

	conn *grpc.ClientConn
}

func (c *clients) Uploads() UploadsClient {
	return c.uploads
}

func (c *clients) Reports() ReportsClient {
	return c.reports
}

func (c *clients) Hunts() HuntsClient {
	return c.hunts
}

func (c *clients) SecurityReports() SecurityReportsClient {
	return c.securityReports
}

func (c *clients) SecurityPolicies() SecurityPoliciesClient {
	return c.securityPolicies
}

func (c *clients) SecurityFindings() SecurityFindingsClient {
	return c.securityFindings
}

func (c *clients) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}
