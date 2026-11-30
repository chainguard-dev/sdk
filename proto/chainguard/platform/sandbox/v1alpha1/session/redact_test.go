/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	sessionv1alpha1 "chainguard.dev/sdk/proto/chainguard/platform/sandbox/v1alpha1/session"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestGoogleCredentialRedacted: the attach request, the Google credential,
// its kinds, and their oneof wrappers render through fmt (every verb) and
// slog (text and JSON) with no token or client secret, and keep the fields
// that are not secret.
func TestGoogleCredentialRedacted(t *testing.T) {
	token := fmt.Sprintf("ya29.access-%d", rand.Int64())
	refresh := fmt.Sprintf("1//refresh-%d", rand.Int64())
	secret := fmt.Sprintf("GOCSPX-secret-%d", rand.Int64())
	grant := fmt.Sprintf("grant-%d", rand.Int64())
	account := fmt.Sprintf("dev-%d@example.com", rand.Int64())
	client := fmt.Sprintf("client-%d.apps.googleusercontent.com", rand.Int64())
	apiKey := fmt.Sprintf("sk-ant-api-%d", rand.Int64())
	awsSecret := fmt.Sprintf("aws-secret-%d", rand.Int64())
	azureToken := fmt.Sprintf("eyJ0eXAi.azure-%d.sig", rand.Int64())
	tenant := fmt.Sprintf("tenant-%d", rand.Int64())
	awsToken := fmt.Sprintf("IQoJ-session-%d", rand.Int64())
	akid := fmt.Sprintf("ASIA%d", rand.Int64())
	mcpToken := fmt.Sprintf("lin_oauth_%d", rand.Int64())
	mcpServer := fmt.Sprintf("linear-%d", rand.Int64())
	secrets := []string{token, refresh, secret, grant, apiKey, awsSecret, awsToken, azureToken, mcpToken}

	access := &sessionv1alpha1.AttachRequest_GoogleCredential_Access{Token: token, Expiry: timestamppb.New(time.Unix(1_800_000_000, 0))}
	accessKind := &sessionv1alpha1.AttachRequest_GoogleCredential_Access_{Access: access}
	accessCred := &sessionv1alpha1.AttachRequest_GoogleCredential{Account: account, Kind: accessKind}
	refreshMsg := &sessionv1alpha1.AttachRequest_GoogleCredential_Refresh{RefreshToken: refresh, ClientId: client, ClientSecret: secret}
	refreshKind := &sessionv1alpha1.AttachRequest_GoogleCredential_Refresh_{Refresh: refreshMsg}
	refreshCred := &sessionv1alpha1.AttachRequest_GoogleCredential{Account: account, Kind: refreshKind}
	accessInput := &sessionv1alpha1.AttachRequest_GoogleCredential_{GoogleCredential: accessCred}
	refreshInput := &sessionv1alpha1.AttachRequest_GoogleCredential_{GoogleCredential: refreshCred}
	anthropic := &sessionv1alpha1.AttachRequest_ModelCredential_Anthropic{Secret: apiKey, Source: sessionv1alpha1.AttachRequest_ModelCredential_Anthropic_SOURCE_API_KEY}
	anthropicKind := &sessionv1alpha1.AttachRequest_ModelCredential_Anthropic_{Anthropic: anthropic}
	anthropicCred := &sessionv1alpha1.AttachRequest_ModelCredential{Kind: anthropicKind}
	vertexKind := &sessionv1alpha1.AttachRequest_ModelCredential_Vertex{Vertex: refreshCred}
	vertexCred := &sessionv1alpha1.AttachRequest_ModelCredential{Kind: vertexKind}
	anthropicInput := &sessionv1alpha1.AttachRequest_ModelCredential_{ModelCredential: anthropicCred}
	vertexInput := &sessionv1alpha1.AttachRequest_ModelCredential_{ModelCredential: vertexCred}
	awsCred := &sessionv1alpha1.AttachRequest_AWSCredential{AccessKeyId: akid, SecretAccessKey: awsSecret, SessionToken: awsToken, Expiry: timestamppb.New(time.Unix(1_800_000_000, 0))}
	awsInput := &sessionv1alpha1.AttachRequest_AwsCredential{AwsCredential: awsCred}
	azureCred := &sessionv1alpha1.AttachRequest_AzureCredential{TenantId: tenant, Tokens: []*sessionv1alpha1.AttachRequest_AzureCredential_Token{{Resource: "https://management.azure.com/", Token: azureToken, Expiry: timestamppb.New(time.Unix(1_800_000_000, 0))}}}
	azureInput := &sessionv1alpha1.AttachRequest_AzureCredential_{AzureCredential: azureCred}
	mcpCred := &sessionv1alpha1.AttachRequest_MCPCredential{Servers: []*sessionv1alpha1.AttachRequest_MCPCredential_Server{{Name: mcpServer, Url: "https://mcp.linear.app/mcp", Transport: sessionv1alpha1.AttachRequest_MCPCredential_TRANSPORT_HTTP, Token: mcpToken, Expiry: timestamppb.New(time.Unix(1_800_000_000, 0))}}}
	mcpInput := &sessionv1alpha1.AttachRequest_McpCredential{McpCredential: mcpCred}

	tests := []struct {
		name string
		v    any
		// keep is what the rendering must still say.
		keep []string
	}{{
		name: "mcp request",
		v:    &sessionv1alpha1.AttachRequest{Input: mcpInput},
		keep: []string{mcpServer, "mcp.linear.app", "REDACTED"},
	}, {
		name: "mcp input",
		v:    mcpInput,
		keep: []string{"mcp_credential", mcpServer},
	}, {
		name: "mcp credential",
		v:    mcpCred,
		keep: []string{mcpServer, "TRANSPORT_HTTP"},
	}, {
		name: "mcp server",
		v:    mcpCred.GetServers()[0],
		keep: []string{"mcp.linear.app"},
	}, {
		name: "azure request",
		v:    &sessionv1alpha1.AttachRequest{Input: azureInput},
		keep: []string{tenant, "management.azure.com", "REDACTED"},
	}, {
		name: "azure input",
		v:    azureInput,
		keep: []string{"azure_credential", tenant},
	}, {
		name: "azure credential",
		v:    azureCred,
		keep: []string{tenant},
	}, {
		name: "azure token",
		v:    azureCred.GetTokens()[0],
		keep: []string{"management.azure.com"},
	}, {
		name: "aws request",
		v:    &sessionv1alpha1.AttachRequest{Input: awsInput},
		keep: []string{akid, "REDACTED"},
	}, {
		name: "aws input",
		v:    awsInput,
		keep: []string{"aws_credential", akid},
	}, {
		name: "aws credential",
		v:    awsCred,
		keep: []string{akid},
	}, {
		name: "access request",
		v:    &sessionv1alpha1.AttachRequest{Input: accessInput},
		keep: []string{account, "REDACTED"},
	}, {
		name: "refresh request",
		v:    &sessionv1alpha1.AttachRequest{Input: refreshInput},
		keep: []string{account, client, "REDACTED"},
	}, {
		name: "grant request",
		v:    &sessionv1alpha1.AttachRequest{Input: &sessionv1alpha1.AttachRequest_Grant_{Grant: &sessionv1alpha1.AttachRequest_Grant{Token: grant, Identity: account}}},
		keep: []string{account, "REDACTED"},
	}, {
		name: "anthropic request",
		v:    &sessionv1alpha1.AttachRequest{Input: anthropicInput},
		keep: []string{"SOURCE_API_KEY", "REDACTED"},
	}, {
		name: "vertex request",
		v:    &sessionv1alpha1.AttachRequest{Input: vertexInput},
		keep: []string{account, client, "REDACTED"},
	}, {
		name: "anthropic input",
		v:    anthropicInput,
		keep: []string{"model_credential", "SOURCE_API_KEY"},
	}, {
		name: "vertex input",
		v:    vertexInput,
		keep: []string{"model_credential", account, client},
	}, {
		name: "anthropic credential",
		v:    anthropicCred,
		keep: []string{"SOURCE_API_KEY"},
	}, {
		name: "vertex credential",
		v:    vertexCred,
		keep: []string{account, client},
	}, {
		name: "anthropic kind",
		v:    anthropicKind,
		keep: []string{"anthropic", "SOURCE_API_KEY"},
	}, {
		name: "vertex kind",
		v:    vertexKind,
		keep: []string{"vertex", client},
	}, {
		name: "anthropic",
		v:    anthropic,
		keep: []string{"SOURCE_API_KEY"},
	}, {
		name: "access input",
		v:    accessInput,
		keep: []string{"google_credential", account},
	}, {
		name: "refresh input",
		v:    refreshInput,
		keep: []string{"google_credential", account, client},
	}, {
		name: "access credential",
		v:    accessCred,
		keep: []string{account},
	}, {
		name: "refresh credential",
		v:    refreshCred,
		keep: []string{account, client},
	}, {
		name: "access kind",
		v:    accessKind,
		keep: []string{"access", "expiry"},
	}, {
		name: "refresh kind",
		v:    refreshKind,
		keep: []string{"refresh", client},
	}, {
		name: "access",
		v:    access,
		keep: []string{"expiry"},
	}, {
		name: "refresh",
		v:    refreshMsg,
		keep: []string{client},
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			slog.New(slog.NewJSONHandler(&buf, nil)).Info("frame", "v", tt.v)
			slog.New(slog.NewTextHandler(&buf, nil)).Info("frame", "v", tt.v)
			for _, out := range []string{
				fmt.Sprint(tt.v),
				fmt.Sprintf("%v", tt.v),
				fmt.Sprintf("%+v", tt.v),
				fmt.Sprintf("%#v", tt.v),
				fmt.Sprintf("%s", tt.v),
				fmt.Sprintf("%q", tt.v),
				fmt.Sprintf("%v", []any{tt.v}),
				buf.String(),
			} {
				for _, s := range secrets {
					if strings.Contains(out, s) {
						t.Errorf("rendering: got = %q, want = no %q", out, s)
					}
				}
				for _, k := range tt.keep {
					if !strings.Contains(out, k) {
						t.Errorf("rendering: got = %q, want = it to say %q", out, k)
					}
				}
			}
		})
	}
}

// TestGoogleCredentialRedactedNil: a nil request, credential, or wrapper
// renders as <nil>.
func TestGoogleCredentialRedactedNil(t *testing.T) {
	for _, v := range []any{
		(*sessionv1alpha1.AttachRequest)(nil),
		(*sessionv1alpha1.AttachRequest_GoogleCredential_)(nil),
		(*sessionv1alpha1.AttachRequest_GoogleCredential)(nil),
		(*sessionv1alpha1.AttachRequest_GoogleCredential_Access_)(nil),
		(*sessionv1alpha1.AttachRequest_GoogleCredential_Refresh_)(nil),
		(*sessionv1alpha1.AttachRequest_GoogleCredential_Access)(nil),
		(*sessionv1alpha1.AttachRequest_GoogleCredential_Refresh)(nil),
		(*sessionv1alpha1.AttachRequest_ModelCredential_)(nil),
		(*sessionv1alpha1.AttachRequest_ModelCredential)(nil),
		(*sessionv1alpha1.AttachRequest_ModelCredential_Anthropic_)(nil),
		(*sessionv1alpha1.AttachRequest_ModelCredential_Vertex)(nil),
		(*sessionv1alpha1.AttachRequest_ModelCredential_Anthropic)(nil),
	} {
		if got, want := fmt.Sprint(v), "<nil>"; got != want {
			t.Errorf("%T: got = %q, want = %q", v, got, want)
		}
	}
}

// TestGoogleCredentialFieldsDebugRedact: the token, refresh token, and
// client secret are marked debug_redact, for the renderers that honour it.
func TestGoogleCredentialFieldsDebugRedact(t *testing.T) {
	for _, tt := range []struct {
		msg   protoreflect.ProtoMessage
		field protoreflect.Name
		want  bool
	}{{
		msg: &sessionv1alpha1.AttachRequest_GoogleCredential_Access{}, field: "token", want: true,
	}, {
		msg: &sessionv1alpha1.AttachRequest_GoogleCredential_Access{}, field: "expiry",
	}, {
		msg: &sessionv1alpha1.AttachRequest_GoogleCredential_Refresh{}, field: "refresh_token", want: true,
	}, {
		msg: &sessionv1alpha1.AttachRequest_GoogleCredential_Refresh{}, field: "client_id",
	}, {
		msg: &sessionv1alpha1.AttachRequest_GoogleCredential_Refresh{}, field: "client_secret", want: true,
	}, {
		msg: &sessionv1alpha1.AttachRequest_GoogleCredential{}, field: "account",
	}, {
		msg: &sessionv1alpha1.AttachRequest_ModelCredential_Anthropic{}, field: "secret", want: true,
	}, {
		msg: &sessionv1alpha1.AttachRequest_ModelCredential_Anthropic{}, field: "expiry",
	}} {
		fd := tt.msg.ProtoReflect().Descriptor().Fields().ByName(tt.field)
		opts, _ := fd.Options().(*descriptorpb.FieldOptions)
		if got := opts.GetDebugRedact(); got != tt.want {
			t.Errorf("%s.%s debug_redact: got = %t, want = %t", tt.msg.ProtoReflect().Descriptor().Name(), tt.field, got, tt.want)
		}
	}
}
