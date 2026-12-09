/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package test_test

import (
	"context"
	"fmt"

	policies "chainguard.dev/sdk/proto/platform/policies/v1"
	"chainguard.dev/sdk/proto/platform/policies/v1/test"
)

// ExampleMockPoliciesClients demonstrates how to use the mock clients
// for testing code that depends on the Policies API.
func ExampleMockPoliciesClients() {
	ctx := context.Background()

	// Create a mock with configured responses
	mock := &test.MockPoliciesClients{
		PoliciesOnClient: test.MockPoliciesClient{
			OnListPolicies: []test.OnListPolicies{{
				Given: &policies.PolicyFilter{},
				List: &policies.PolicyList{
					Items: []*policies.Policy{{
						Id:   "policy-1",
						Name: "example-policy",
					}},
				},
			}},
		},
	}

	// Use the mock in your code
	pc := mock.Policies()
	list, err := pc.ListPolicies(ctx, &policies.PolicyFilter{})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Printf("Found %d policies\n", len(list.Items))
	// Output: Found 1 policies
}

// ExampleMockPoliciesClient_CreatePolicy demonstrates mocking policy creation.
func ExampleMockPoliciesClient_CreatePolicy() {
	ctx := context.Background()

	mock := &test.MockPoliciesClient{
		OnCreatePolicy: []test.OnCreatePolicy{{
			Given: &policies.CreatePolicyRequest{
				Policy: &policies.Policy{
					Name:                  "new-policy",
					SupportedResourceType: "registry.chainguard.dev/Repo@v1",
				},
			},
			Created: &policies.Policy{
				Id:   "policy-123",
				Name: "new-policy",
			},
		}},
	}

	created, err := mock.CreatePolicy(ctx, &policies.CreatePolicyRequest{
		Policy: &policies.Policy{
			Name:                  "new-policy",
			SupportedResourceType: "registry.chainguard.dev/Repo@v1",
		},
	})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Printf("Created policy: %s\n", created.Id)
	// Output: Created policy: policy-123
}

// ExampleMockPoliciesClient_UpdatePolicy demonstrates mocking policy updates.
func ExampleMockPoliciesClient_UpdatePolicy() {
	ctx := context.Background()

	mock := &test.MockPoliciesClient{
		OnUpdatePolicy: []test.OnUpdatePolicy{{
			Given: &policies.Policy{
				Id:   "policy-1",
				Name: "updated-name",
			},
			Updated: &policies.Policy{
				Id:   "policy-1",
				Name: "updated-name",
			},
		}},
	}

	updated, err := mock.UpdatePolicy(ctx, &policies.Policy{
		Id:   "policy-1",
		Name: "updated-name",
	})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Printf("Updated policy: %s\n", updated.Name)
	// Output: Updated policy: updated-name
}

// ExampleMockPoliciesClient_ListPolicies demonstrates mocking policy listing.
func ExampleMockPoliciesClient_ListPolicies() {
	ctx := context.Background()

	mock := &test.MockPoliciesClient{
		OnListPolicies: []test.OnListPolicies{{
			Given: &policies.PolicyFilter{},
			List: &policies.PolicyList{
				Items: []*policies.Policy{{
					Id:   "policy-1",
					Name: "first-policy",
				}, {
					Id:   "policy-2",
					Name: "second-policy",
				}},
			},
		}},
	}

	list, err := mock.ListPolicies(ctx, &policies.PolicyFilter{})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Printf("Found %d policies\n", len(list.Items))
	// Output: Found 2 policies
}

// ExampleMockPoliciesClient_DeletePolicy demonstrates mocking policy deletion.
func ExampleMockPoliciesClient_DeletePolicy() {
	ctx := context.Background()

	mock := &test.MockPoliciesClient{
		OnDeletePolicy: []test.OnDeletePolicy{{
			Given: &policies.DeletePolicyRequest{
				Id: "policy-1",
			},
		}},
	}

	_, err := mock.DeletePolicy(ctx, &policies.DeletePolicyRequest{
		Id: "policy-1",
	})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Println("Policy deleted successfully")
	// Output: Policy deleted successfully
}

// ExampleMockPoliciesClient_ValidatePolicy demonstrates mocking the
// dry-run validate endpoint used by `chainctl policy custom validate`.
//
// The resource types are required: an expression is validated against the
// input document the type it is evaluated for supplies, and naming several
// validates the expression once per type, the way a manifest declaring
// several expands into one policy each.
func ExampleMockPoliciesClient_ValidatePolicy() {
	ctx := context.Background()

	req := &policies.ValidatePolicyRequest{
		Expression: `package chainguard.policies
default allow = true`,
		Type:                   policies.ExpressionType_EXPRESSION_TYPE_REGO,
		SupportedResourceTypes: []string{"registry.chainguard.dev/Repo@v1"},
	}

	mock := &test.MockPoliciesClient{
		OnValidatePolicy: []test.OnValidatePolicy{{
			Given:    req,
			Response: &policies.ValidatePolicyResponse{Valid: true},
		}},
	}

	resp, err := mock.ValidatePolicy(ctx, req)
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Printf("Valid: %v\n", resp.GetValid())
}

// ExampleMockPoliciesClient_ListResourceTypes demonstrates mocking the list
// of resource types an organization manages policies for.
func ExampleMockPoliciesClient_ListResourceTypes() {
	ctx := context.Background()

	req := &policies.ListResourceTypesRequest{ParentId: "org-1"}
	mock := &test.MockPoliciesClient{
		OnListResourceTypes: []test.OnListResourceTypes{{
			Given: req,
			Response: &policies.ListResourceTypesResponse{
				ResourceTypes: []string{
					"libraries.chainguard.dev/NPMPackage@v1",
					"registry.chainguard.dev/Repo@v1",
				},
			},
		}},
	}

	resp, err := mock.ListResourceTypes(ctx, req)
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	for _, rt := range resp.GetResourceTypes() {
		fmt.Println(rt)
	}
	// Output:
	// libraries.chainguard.dev/NPMPackage@v1
	// registry.chainguard.dev/Repo@v1
}

// ExampleMockBindingsClient_CreateBinding demonstrates mocking binding creation.
func ExampleMockBindingsClient_CreateBinding() {
	ctx := context.Background()

	mock := &test.MockBindingsClient{
		OnCreateBinding: []test.OnCreateBinding{{
			Given: &policies.CreateBindingRequest{
				Binding: &policies.Binding{
					Policy: "policy-1",
				},
			},
			Created: &policies.Binding{
				Id:     "binding-123",
				Policy: "policy-1",
			},
		}},
	}

	created, err := mock.CreateBinding(ctx, &policies.CreateBindingRequest{
		Binding: &policies.Binding{
			Policy: "policy-1",
		},
	})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Printf("Created binding: %s\n", created.Id)
	// Output: Created binding: binding-123
}

// ExampleMockBindingsClient_UpdateBinding demonstrates mocking binding updates.
func ExampleMockBindingsClient_UpdateBinding() {
	ctx := context.Background()

	mock := &test.MockBindingsClient{
		OnUpdateBinding: []test.OnUpdateBinding{{
			Given: &policies.Binding{
				Id:     "binding-1",
				Policy: "policy-2",
			},
			Updated: &policies.Binding{
				Id:     "binding-1",
				Policy: "policy-2",
			},
		}},
	}

	updated, err := mock.UpdateBinding(ctx, &policies.Binding{
		Id:     "binding-1",
		Policy: "policy-2",
	})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Printf("Updated binding policy: %s\n", updated.Policy)
	// Output: Updated binding policy: policy-2
}

// ExampleMockBindingsClient_ListBindings demonstrates mocking binding listing.
func ExampleMockBindingsClient_ListBindings() {
	ctx := context.Background()

	mock := &test.MockBindingsClient{
		OnListBindings: []test.OnListBindings{{
			Given: &policies.BindingFilter{},
			List: &policies.BindingList{
				Items: []*policies.Binding{{
					Id:     "binding-1",
					Policy: "policy-1",
				}, {
					Id:     "binding-2",
					Policy: "policy-2",
				}},
			},
		}},
	}

	list, err := mock.ListBindings(ctx, &policies.BindingFilter{})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Printf("Found %d bindings\n", len(list.Items))
	// Output: Found 2 bindings
}

// ExampleMockBindingsClient_CountBindings demonstrates mocking binding counts.
func ExampleMockBindingsClient_CountBindings() {
	ctx := context.Background()

	mock := &test.MockBindingsClient{
		OnCountBindings: []test.OnCountBindings{{
			Given: &policies.BindingCountFilter{},
			List: &policies.BindingCountList{
				Items: []*policies.BindingCount{{
					Policy: "policy-1",
					Mode:   policies.PolicyMode_POLICY_MODE_ENFORCED,
					Count:  2,
				}},
			},
		}},
	}

	counts, err := mock.CountBindings(ctx, &policies.BindingCountFilter{})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	for _, c := range counts.Items {
		fmt.Printf("%s %s: %d\n", c.Policy, c.Mode, c.Count)
	}
	// Output: policy-1 POLICY_MODE_ENFORCED: 2
}

// ExampleMockBindingsClient_DeleteBinding demonstrates mocking binding deletion.
func ExampleMockBindingsClient_DeleteBinding() {
	ctx := context.Background()

	mock := &test.MockBindingsClient{
		OnDeleteBinding: []test.OnDeleteBinding{{
			Given: &policies.DeleteBindingRequest{
				Id: "binding-1",
			},
		}},
	}

	_, err := mock.DeleteBinding(ctx, &policies.DeleteBindingRequest{
		Id: "binding-1",
	})
	if err != nil {
		fmt.Printf("error: %v\n", err)
		return
	}

	fmt.Println("Binding deleted successfully")
	// Output: Binding deleted successfully
}
