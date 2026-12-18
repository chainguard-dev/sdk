/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package environmentv1alpha1

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
)

func TestKernelModulesValidate(t *testing.T) {
	for _, tc := range []struct {
		name, params string
		loader       KernelModuleLoader
		valid        bool
	}{
		{name: "tun", valid: true},
		{name: strings.Repeat("a", 55), params: strings.Repeat("x", 4096), loader: 1, valid: true},
		{name: strings.Repeat("a", 56)},
		{name: "tun", params: strings.Repeat("x", 4097)},
		{name: "tun", params: "a\nb"},
		{name: "tun", params: "\x7f"},
		{name: "tun", params: "é"},
		{name: "tun", loader: KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS, valid: true},
		{name: "tun", loader: KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS, params: "x=1"},
		{name: "tun", loader: 99},
		{name: "tun", loader: -1},
		{name: "../tun"}, {name: "/tun"}, {name: "tun.ko"}, {name: "foo-bar"}, {name: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := &KernelModules{Loader: tc.loader, Modules: map[string]*KernelModuleConfig{tc.name: {Params: tc.params}}}
			if err := k.Validate(); (err == nil) != tc.valid {
				t.Errorf("Validate(name=%q, params=%q, loader=%v) returned %v, expected valid=%t", tc.name, tc.params, tc.loader, err, tc.valid)
			}
		})
	}
}

func TestParseKernelModuleLoader(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  KernelModuleLoader
		valid bool
	}{
		{input: "", want: KernelModuleLoader_KERNEL_MODULE_LOADER_UNSPECIFIED, valid: true},
		{input: "platform", want: KernelModuleLoader_KERNEL_MODULE_LOADER_PLATFORM, valid: true},
		{input: "unknown"},
		{input: "view"},
		{input: "rootfs", want: KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS, valid: true},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseKernelModuleLoader(tc.input)
			if got != tc.want || (err == nil) != tc.valid {
				t.Errorf("ParseKernelModuleLoader(%q) returned (%v, %v), expected loader=%v, valid=%t", tc.input, got, err, tc.want, tc.valid)
			}
		})
	}
}

func TestKernelModuleOverrides(t *testing.T) {
	base := &KernelModules{Loader: 1, Modules: map[string]*KernelModuleConfig{"dummy": {Params: "numdummies=3"}}}
	for _, tc := range []struct {
		name string
		edit *KernelModuleOverride
		want string
	}{
		{name: "preserve", edit: &KernelModuleOverride{}, want: "numdummies=3"},
		{name: "replace", edit: &KernelModuleOverride{Params: new("numdummies=4")}, want: "numdummies=4"},
		{name: "clear", edit: &KernelModuleOverride{Params: new("")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edits := &KernelModuleOverrides{Loader: new(KernelModuleLoader_KERNEL_MODULE_LOADER_UNSPECIFIED), Modules: map[string]*KernelModuleOverride{"dummy": tc.edit, "tun": {}}}
			got, err := edits.Apply(base)
			want := &KernelModules{Modules: map[string]*KernelModuleConfig{"dummy": {Params: tc.want}, "tun": {}}}
			if err != nil || !proto.Equal(got, want) {
				t.Errorf("Apply(%v, %v) returned (%v, %v), expected %v", edits, base, got, err, want)
			}
			if base.Modules["dummy"].Params != "numdummies=3" || base.Loader != 1 || len(base.Modules) != 1 {
				t.Errorf("Apply(%v) modified inherited selection: %v", edits, base)
			}
		})
	}
}

func TestRootfsKernelModuleOverrides(t *testing.T) {
	base := &KernelModules{Loader: KernelModuleLoader_KERNEL_MODULE_LOADER_PLATFORM, Modules: map[string]*KernelModuleConfig{"dummy": {Params: "numdummies=3"}}}
	for _, tc := range []struct {
		name  string
		edit  *KernelModuleOverride
		valid bool
	}{
		{name: "inherited parameters"},
		{name: "preserved parameters", edit: &KernelModuleOverride{}},
		{name: "cleared parameters", edit: &KernelModuleOverride{Params: new("")}, valid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edits := &KernelModuleOverrides{Loader: new(KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS)}
			if tc.edit != nil {
				edits.Modules = map[string]*KernelModuleOverride{"dummy": tc.edit}
			}
			got, err := edits.Apply(base)
			if (err == nil) != tc.valid {
				t.Fatalf("Apply(%v, %v) returned (%v, %v), expected valid=%t", edits, base, got, err, tc.valid)
			}
			if wantErr := `kernel module "dummy": loader rootfs takes no parameters, and "numdummies=3" is inherited; clear it`; !tc.valid && err.Error() != wantErr {
				t.Errorf("Apply(%v, %v) returned error %q, expected %q", edits, base, err, wantErr)
			}
			if tc.valid {
				want := &KernelModules{Loader: KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS, Modules: map[string]*KernelModuleConfig{"dummy": {}}}
				if !proto.Equal(got, want) {
					t.Errorf("Apply(%v, %v) returned %v, expected %v", edits, base, got, want)
				}
			}
			if base.GetLoader() != KernelModuleLoader_KERNEL_MODULE_LOADER_PLATFORM || base.Modules["dummy"].GetParams() != "numdummies=3" {
				t.Errorf("Apply(%v) changed base to %v, expected platform/dummy/numdummies=3", edits, base)
			}
		})
	}
}
