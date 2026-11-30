/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package sessionv1alpha1

import (
	"fmt"
	"io"
	"log/slog"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// The owner's Google credential rides AttachRequest.google_credential, and
// claude's model credential AttachRequest.model_credential, and
// protobuf-go's own String ignores debug_redact. The attach request, each
// credential, its kinds, and their oneof wrappers therefore render through
// redactedText under fmt (every verb) and slog, so a frame that reaches a log
// or an error by accident carries no token or client secret. A
// debug_redact string set anywhere in the rendered message, the delegation
// grant's token included, reads as redacted.

// redacted stands in for a set debug_redact string field.
const redacted = "REDACTED"

// redactedText is m in the text format, single-line, with each set
// debug_redact field replaced: a string by redacted, any other kind cleared.
// A nil message is "<nil>".
func redactedText(m proto.Message) string {
	if m == nil || !m.ProtoReflect().IsValid() {
		return "<nil>"
	}
	c := proto.Clone(m)
	redact(c.ProtoReflect())
	return prototext.MarshalOptions{}.Format(c)
}

// redact replaces m's set debug_redact fields in place, at every depth.
func redact(m protoreflect.Message) {
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case debugRedact(fd):
			if fd.Kind() == protoreflect.StringKind && !fd.IsList() {
				m.Set(fd, protoreflect.ValueOfString(redacted))
			} else {
				m.Clear(fd)
			}
		case fd.IsMap():
			if fd.MapValue().Message() != nil {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					redact(mv.Message())
					return true
				})
			}
		case fd.IsList():
			if fd.Message() != nil {
				l := v.List()
				for i := range l.Len() {
					redact(l.Get(i).Message())
				}
			}
		case fd.Message() != nil:
			redact(v.Message())
		}
		return true
	})
}

// debugRedact reports whether fd is marked debug_redact.
func debugRedact(fd protoreflect.FieldDescriptor) bool {
	opts, ok := fd.Options().(*descriptorpb.FieldOptions)
	return ok && opts.GetDebugRedact()
}

// writeRedacted writes text to f, whatever the verb.
func writeRedacted(f fmt.State, text string) { _, _ = io.WriteString(f, text) }

// Format renders the request with its credentials redacted.
func (x *AttachRequest) Format(f fmt.State, _ rune) { writeRedacted(f, redactedText(x)) }

// LogValue renders the request with its credentials redacted.
func (x *AttachRequest) LogValue() slog.Value { return slog.StringValue(redactedText(x)) }

// Format renders the input with its credential redacted.
func (x *AttachRequest_GoogleCredential_) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the input with its credential redacted.
func (x *AttachRequest_GoogleCredential_) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_GoogleCredential_) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "google_credential:{" + redactedText(x.GoogleCredential) + "}"
}

// Format renders the credential with its token and client secret redacted.
func (x *AttachRequest_GoogleCredential) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the credential with its token and client secret redacted.
func (x *AttachRequest_GoogleCredential) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

// Format renders the kind with its token redacted.
func (x *AttachRequest_GoogleCredential_Access_) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the kind with its token redacted.
func (x *AttachRequest_GoogleCredential_Access_) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_GoogleCredential_Access_) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "access:{" + redactedText(x.Access) + "}"
}

// Format renders the kind with its refresh token and client secret redacted.
func (x *AttachRequest_GoogleCredential_Refresh_) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the kind with its refresh token and client secret
// redacted.
func (x *AttachRequest_GoogleCredential_Refresh_) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_GoogleCredential_Refresh_) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "refresh:{" + redactedText(x.Refresh) + "}"
}

// Format renders the access token redacted.
func (x *AttachRequest_GoogleCredential_Access) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the access token redacted.
func (x *AttachRequest_GoogleCredential_Access) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

// Format renders the refresh credential with its token and client secret
// redacted.
func (x *AttachRequest_GoogleCredential_Refresh) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the refresh credential with its token and client secret
// redacted.
func (x *AttachRequest_GoogleCredential_Refresh) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

// Format renders the input with its credential redacted.
func (x *AttachRequest_ModelCredential_) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the input with its credential redacted.
func (x *AttachRequest_ModelCredential_) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_ModelCredential_) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "model_credential:{" + redactedText(x.ModelCredential) + "}"
}

// Format renders the credential with its secret redacted.
func (x *AttachRequest_ModelCredential) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the credential with its secret redacted.
func (x *AttachRequest_ModelCredential) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

// Format renders the kind with its secret redacted.
func (x *AttachRequest_ModelCredential_Anthropic_) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the kind with its secret redacted.
func (x *AttachRequest_ModelCredential_Anthropic_) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_ModelCredential_Anthropic_) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "anthropic:{" + redactedText(x.Anthropic) + "}"
}

// Format renders the kind with its token and client secret redacted.
func (x *AttachRequest_ModelCredential_Vertex) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the kind with its token and client secret redacted.
func (x *AttachRequest_ModelCredential_Vertex) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_ModelCredential_Vertex) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "vertex:{" + redactedText(x.Vertex) + "}"
}

// Format renders the Anthropic credential with its secret redacted.
func (x *AttachRequest_ModelCredential_Anthropic) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the Anthropic credential with its secret redacted.
func (x *AttachRequest_ModelCredential_Anthropic) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

var (
	_ fmt.Formatter  = (*AttachRequest)(nil)
	_ slog.LogValuer = (*AttachRequest)(nil)
	_ fmt.Formatter  = (*AttachRequest_GoogleCredential_)(nil)
	_ slog.LogValuer = (*AttachRequest_GoogleCredential_)(nil)
	_ fmt.Formatter  = (*AttachRequest_GoogleCredential)(nil)
	_ slog.LogValuer = (*AttachRequest_GoogleCredential)(nil)
	_ fmt.Formatter  = (*AttachRequest_GoogleCredential_Access_)(nil)
	_ slog.LogValuer = (*AttachRequest_GoogleCredential_Access_)(nil)
	_ fmt.Formatter  = (*AttachRequest_GoogleCredential_Refresh_)(nil)
	_ slog.LogValuer = (*AttachRequest_GoogleCredential_Refresh_)(nil)
	_ fmt.Formatter  = (*AttachRequest_GoogleCredential_Access)(nil)
	_ slog.LogValuer = (*AttachRequest_GoogleCredential_Access)(nil)
	_ fmt.Formatter  = (*AttachRequest_GoogleCredential_Refresh)(nil)
	_ slog.LogValuer = (*AttachRequest_GoogleCredential_Refresh)(nil)
	_ fmt.Formatter  = (*AttachRequest_ModelCredential_)(nil)
	_ slog.LogValuer = (*AttachRequest_ModelCredential_)(nil)
	_ fmt.Formatter  = (*AttachRequest_ModelCredential)(nil)
	_ slog.LogValuer = (*AttachRequest_ModelCredential)(nil)
	_ fmt.Formatter  = (*AttachRequest_ModelCredential_Anthropic_)(nil)
	_ slog.LogValuer = (*AttachRequest_ModelCredential_Anthropic_)(nil)
	_ fmt.Formatter  = (*AttachRequest_ModelCredential_Vertex)(nil)
	_ slog.LogValuer = (*AttachRequest_ModelCredential_Vertex)(nil)
	_ fmt.Formatter  = (*AttachRequest_ModelCredential_Anthropic)(nil)
	_ slog.LogValuer = (*AttachRequest_ModelCredential_Anthropic)(nil)
)

// Format renders the input with its credential redacted.
func (x *AttachRequest_AwsCredential) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the input with its credential redacted.
func (x *AttachRequest_AwsCredential) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_AwsCredential) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "aws_credential:{" + redactedText(x.AwsCredential) + "}"
}

// Format renders the credential with its secret and session token redacted.
func (x *AttachRequest_AWSCredential) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the credential with its secret and session token
// redacted.
func (x *AttachRequest_AWSCredential) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

// Format renders the input with its tokens redacted.
func (x *AttachRequest_AzureCredential_) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the input with its tokens redacted.
func (x *AttachRequest_AzureCredential_) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_AzureCredential_) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "azure_credential:{" + redactedText(x.AzureCredential) + "}"
}

// Format renders the credential with its tokens redacted.
func (x *AttachRequest_AzureCredential) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the credential with its tokens redacted.
func (x *AttachRequest_AzureCredential) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

// Format renders the token with its value redacted.
func (x *AttachRequest_AzureCredential_Token) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the token with its value redacted.
func (x *AttachRequest_AzureCredential_Token) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

// Format renders the input with its tokens redacted.
func (x *AttachRequest_McpCredential) Format(f fmt.State, _ rune) {
	writeRedacted(f, x.redactedText())
}

// LogValue renders the input with its tokens redacted.
func (x *AttachRequest_McpCredential) LogValue() slog.Value {
	return slog.StringValue(x.redactedText())
}

func (x *AttachRequest_McpCredential) redactedText() string {
	if x == nil {
		return "<nil>"
	}
	return "mcp_credential:{" + redactedText(x.McpCredential) + "}"
}

// Format renders the credential with its tokens redacted.
func (x *AttachRequest_MCPCredential) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the credential with its tokens redacted.
func (x *AttachRequest_MCPCredential) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}

// Format renders the server with its token redacted.
func (x *AttachRequest_MCPCredential_Server) Format(f fmt.State, _ rune) {
	writeRedacted(f, redactedText(x))
}

// LogValue renders the server with its token redacted.
func (x *AttachRequest_MCPCredential_Server) LogValue() slog.Value {
	return slog.StringValue(redactedText(x))
}
