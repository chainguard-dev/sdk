/*
Copyright 2026 Chainguard, Inc.
SPDX-License-Identifier: Apache-2.0
*/

package environmentv1alpha1

import (
	"fmt"
	"maps"
	"slices"

	"google.golang.org/protobuf/proto"
)

// Validate rejects options that ACID cannot carry into a new guest.
func (k *KernelModules) Validate() error {
	switch k.GetLoader() {
	case KernelModuleLoader_KERNEL_MODULE_LOADER_UNSPECIFIED, KernelModuleLoader_KERNEL_MODULE_LOADER_PLATFORM, KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS:
	default:
		return fmt.Errorf("unsupported kernel module loader %v", k.GetLoader())
	}
	for _, name := range slices.Sorted(maps.Keys(k.GetModules())) {
		if len(name) == 0 || len(name) > 55 {
			return fmt.Errorf("kernel module name %q must contain 1–55 ASCII letters, digits or underscores", name)
		}
		for _, c := range []byte(name) {
			if c != '_' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
				return fmt.Errorf("kernel module name %q must contain only ASCII letters, digits or underscores", name)
			}
		}
		params := k.Modules[name].GetParams()
		if k.GetLoader() == KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS && params != "" {
			return fmt.Errorf("kernel module %q: loader rootfs takes no parameters", name)
		}
		if len(params) > 4096 {
			return fmt.Errorf("kernel module %q parameters exceed 4096 bytes", name)
		}
		for _, c := range []byte(params) {
			if c < 32 || c > 126 {
				return fmt.Errorf("kernel module %q parameters must be printable ASCII", name)
			}
		}
	}
	return nil
}

// ParseKernelModuleLoader accepts the loader names available to ACID authors.
func ParseKernelModuleLoader(s string) (KernelModuleLoader, error) {
	switch s {
	case "":
		return KernelModuleLoader_KERNEL_MODULE_LOADER_UNSPECIFIED, nil
	case "platform":
		return KernelModuleLoader_KERNEL_MODULE_LOADER_PLATFORM, nil
	case "rootfs":
		return KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS, nil
	default:
		return 0, fmt.Errorf("unsupported kernel module loader %q (allowed: platform, rootfs)", s)
	}
}

// NormalizeKernelModules preserves no-module identities and never aliases its input.
func NormalizeKernelModules(k *KernelModules) *KernelModules {
	if len(k.GetModules()) == 0 && k.GetLoader() == KernelModuleLoader_KERNEL_MODULE_LOADER_UNSPECIFIED {
		return nil
	}
	out := proto.CloneOf(k)
	for name, config := range out.Modules {
		if config == nil {
			out.Modules[name] = &KernelModuleConfig{}
		}
	}
	return out
}

// Apply returns the effective selection without modifying the inherited selection.
func (o *KernelModuleOverrides) Apply(inherited *KernelModules) (*KernelModules, error) {
	out := proto.CloneOf(inherited)
	if out == nil {
		out = &KernelModules{}
	}
	if o != nil && o.Loader != nil {
		out.Loader = *o.Loader
	}
	if len(o.GetModules()) > 0 && out.Modules == nil {
		out.Modules = make(map[string]*KernelModuleConfig, len(o.GetModules()))
	}
	for name, edit := range o.GetModules() {
		config := &KernelModuleConfig{Params: out.Modules[name].GetParams()}
		if edit != nil && edit.Params != nil {
			config.Params = *edit.Params
		}
		out.Modules[name] = config
	}
	if out.GetLoader() == KernelModuleLoader_KERNEL_MODULE_LOADER_ROOTFS {
		// The Validate error does not tell the caller that a parameter is inherited.
		for _, name := range slices.Sorted(maps.Keys(out.GetModules())) {
			params := out.Modules[name].GetParams()
			if edit := o.GetModules()[name]; params != "" && (edit == nil || edit.Params == nil) {
				return nil, fmt.Errorf("kernel module %q: loader rootfs takes no parameters, and %q is inherited; clear it", name, params)
			}
		}
	}
	if err := out.Validate(); err != nil {
		return nil, err
	}
	return NormalizeKernelModules(out), nil
}
