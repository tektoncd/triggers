/*
Copyright 2024 The Tekton Authors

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

package v1alpha1_test

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/tektoncd/triggers/pkg/apis/config"
	"github.com/tektoncd/triggers/pkg/apis/triggers/v1alpha1"
)

func TestScheduledTemplateSetDefaults(t *testing.T) {
	tcs := []struct {
		name   string
		config map[string]string
		spec   v1alpha1.ScheduledTemplateSpec
		wantSA string
	}{{
		name:   "empty serviceAccountName defaults to default",
		spec:   v1alpha1.ScheduledTemplateSpec{},
		wantSA: config.DefaultServiceAccountValue,
	}, {
		name: "explicit serviceAccountName is preserved",
		spec: v1alpha1.ScheduledTemplateSpec{
			ServiceAccountName: "tekton-triggers-sa",
		},
		wantSA: "tekton-triggers-sa",
	}, {
		name:   "configured default service account is used",
		config: map[string]string{"default-service-account": "tekton-sa"},
		wantSA: "tekton-sa",
	}, {
		name:   "explicit serviceAccountName wins over configured default",
		config: map[string]string{"default-service-account": "tekton-sa"},
		spec:   v1alpha1.ScheduledTemplateSpec{ServiceAccountName: "mine"},
		wantSA: "mine",
	}, {
		name:   "empty configured default falls back to default",
		config: map[string]string{"default-service-account": ""},
		wantSA: config.DefaultServiceAccountValue,
	}}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			st := &v1alpha1.ScheduledTemplate{Spec: tc.spec}
			ctx := context.Background()
			if tc.config != nil {
				defaults, err := config.NewDefaultsFromMap(tc.config)
				if err != nil {
					t.Fatalf("NewDefaultsFromMap: %v", err)
				}
				ctx = config.ToContext(ctx, &config.Config{Defaults: defaults})
			}
			st.SetDefaults(ctx)
			if d := cmp.Diff(tc.wantSA, st.Spec.ServiceAccountName); d != "" {
				t.Errorf("ServiceAccountName mismatch (-want +got):\n%s", d)
			}
		})
	}
}
