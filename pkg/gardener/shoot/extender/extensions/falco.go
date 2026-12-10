/*
Copyright 2023.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package extensions

import (
	"encoding/json"

	gardener "github.com/gardener/gardener/pkg/apis/core/v1beta1"
	apimachineryRuntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
)

const (
	FalcoExtensionType = "shoot-falco-service"
)

type FalcoServiceConfig struct {
	APIVersion   string        `json:"apiVersion"`
	Kind         string        `json:"kind"`
	FalcoVersion string        `json:"falcoVersion"`
	AutoUpdate   bool          `json:"autoUpdate"`
	Rules        FalcoRules    `json:"rules"`
	Destinations []FalcoDest   `json:"destinations"`
}

type FalcoRules struct {
	Standard []string `json:"standard"`
}

type FalcoDest struct {
	Name string `json:"name"`
}

func newFalcoServiceConfig() *FalcoServiceConfig {
	return &FalcoServiceConfig{
		APIVersion:   "falco.extensions.gardener.cloud/v1alpha1",
		Kind:         "FalcoServiceConfig",
		FalcoVersion: "0.40.0",
		AutoUpdate:   true,
		Rules: FalcoRules{
			Standard: []string{"falco-rules"},
		},
		Destinations: []FalcoDest{
			{Name: "logging"},
		},
	}
}

func NewFalcoExtension() (*gardener.Extension, error) {
	cfg := newFalcoServiceConfig()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	return &gardener.Extension{
		Type:           FalcoExtensionType,
		Disabled:       ptr.To(false),
		ProviderConfig: &apimachineryRuntime.RawExtension{Raw: raw},
	}, nil
}

func DisableFalcoExtension() (*gardener.Extension, error) {
	return &gardener.Extension{
		Type:     FalcoExtensionType,
		Disabled: ptr.To(true),
	}, nil
}
