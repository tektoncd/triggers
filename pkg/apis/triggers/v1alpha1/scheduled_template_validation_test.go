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
	"strings"
	"testing"
	"time"

	pipelinev1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
	"github.com/tektoncd/triggers/pkg/apis/triggers/v1alpha1"
	"github.com/tektoncd/triggers/test"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"knative.dev/pkg/ptr"

	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/runtime"
	"knative.dev/pkg/apis"
)

func simpleResourceScheduledTemplate(t *testing.T) runtime.RawExtension {
	return test.RawExtension(t, pipelinev1.PipelineRun{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "tekton.dev/v1alpha1",
			Kind:       "PipelineRun",
		},
	})
}

func v1beta1ResourceScheduledTemplate(t *testing.T) runtime.RawExtension {
	return test.RawExtension(t, pipelinev1.PipelineRun{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "tekton.dev/v1beta1",
			Kind:       "PipelineRun",
		},
	})
}

func paramResourceScheduledTemplate(t *testing.T) runtime.RawExtension {
	return test.RawExtension(t, pipelinev1.PipelineRun{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "tekton.dev/v1alpha1",
			Kind:       "PipelineRun",
		},
		Spec: pipelinev1.PipelineRunSpec{
			Params: []pipelinev1.Param{
				{
					Name: "message",
					Value: pipelinev1.ParamValue{
						Type:      pipelinev1.ParamTypeString,
						StringVal: "$(tt.params.foo)",
					},
				},
			},
		},
	})
}

func invalidParamTriggerResourceTemplate(t *testing.T) runtime.RawExtension {
	return test.RawExtension(t, pipelinev1.PipelineRun{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "tekton.dev/v1alpha1",
			Kind:       "PipelineRun",
		},
		Spec: pipelinev1.PipelineRunSpec{
			Params: []pipelinev1.Param{
				{
					Name: "message",
					Value: pipelinev1.ParamValue{
						Type:      pipelinev1.ParamTypeString,
						StringVal: "$(.foo)",
					},
				},
			},
		},
	})
}

func TestScheduledTemplate_Validate_OnDelete(t *testing.T) {
	tt := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{
			Name:      strings.Repeat("foo", 64), // Length should be lower than 63
			Namespace: "foo",
		},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule: "* * * * *",
			TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
				Params: []v1alpha1.ParamSpec{{
					Name:        "foo",
					Description: "desc",
					Default:     ptr.String("val"),
				}},
			},
		},
	}
	err := tt.Validate(apis.WithinDelete(context.Background()))
	if err != nil {
		t.Errorf("ScheduledTemplate.Validate() on Delete expected no error, but got one, ScheduledTemplate: %v, error: %v", tt, err)
	}
}

func TestScheduledTemplate_Validate(t *testing.T) {
	tcs := []struct {
		name     string
		template *v1alpha1.ScheduledTemplate
		want     *apis.FieldError
	}{{
		name: "invalid objectmetadata, name too long",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "ttttttttttttttttttttttttttttttttttttttttttttttttttttttttttttttttttt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "Invalid resource name: length must be no more than 63 characters",
			Paths:   []string{"metadata.name"},
		},
	}, {
		name: "valid template",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: nil,
	}, {
		name: "valid template with tekton.dev/v1beta1 PipelineRun",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: v1beta1ResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: nil,
	}, {
		name: "missing resource template",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
				},
			},
		},
		want: apis.ErrMissingOneOf("spec.ref", "spec.resourcetemplates"),
	}, {
		name: "resource template missing kind",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: test.RawExtension(t, pipelinev1.PipelineRun{
							TypeMeta: metav1.TypeMeta{
								APIVersion: "tekton.dev/v1alpha1",
							},
						}),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "missing field(s)",
			Paths:   []string{"spec.resourcetemplates[0].kind"},
		},
	}, {
		name: "resource template missing apiVersion",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: test.RawExtension(t, pipelinev1.PipelineRun{
							TypeMeta: metav1.TypeMeta{
								Kind: "PipelineRun",
							},
						}),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "missing field(s)",
			Paths:   []string{"spec.resourcetemplates[0].apiVersion"},
		},
	}, {
		name: "resource template other kind than tekton resource",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: test.RawExtension(t, pipelinev1.PipelineRun{
							TypeMeta: metav1.TypeMeta{
								APIVersion: "v1",
								Kind:       "batch/Job",
							},
						}),
					}},
				},
			},
		},
		want: nil,
	}, {
		name: "tt.params used in resource template are declared",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: paramResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: nil,
	}, {
		name: "tt.params used in resource template are not declared",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: paramResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "invalid value: undeclared param '$(tt.params.foo)'",
			Paths:   []string{"spec.resourcetemplates[0]"},
			Details: "'$(tt.params.foo)' must be declared in spec.params",
		},
	}, {
		name: "invalid params used in resource template are not declared",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: invalidParamTriggerResourceTemplate(t),
					}},
				},
			},
		},
		want: nil,
	}, {
		name: "invalid params used in resource template are declared",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					Params: []v1alpha1.ParamSpec{{
						Name:        "foo",
						Description: "desc",
						Default:     ptr.String("val"),
					}},
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: invalidParamTriggerResourceTemplate(t),
					}},
				},
			},
		},
		want: nil,
	}, {
		name: "no spec to Scheduledtemplate",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
		},
		want: apis.ErrMissingField("spec"),
	}, {
		name: "invalid schedule not cron format",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "not-a-cron",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "invalid value: expected exactly 5 fields, found 1: [not-a-cron]",
			Paths:   []string{"spec.schedule"},
		},
	}, {
		name: "timeout below one second",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "0 0 * * *",
				Timeout:  &metav1.Duration{Duration: 500 * time.Millisecond},
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "invalid value: 500ms should be at least 1s",
			Paths:   []string{"spec.timeout"},
		},
	}, {
		name: "valid timeout",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "0 0 * * *",
				Timeout:  &metav1.Duration{Duration: 5 * time.Minute},
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: nil,
	}, {
		name: "schedule with TZ prefix",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "TZ=UTC 0 0 * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "invalid value: TZ and CRON_TZ are not supported in schedule",
			Paths:   []string{"spec.schedule"},
		},
	}, {
		name: "schedule with CRON_TZ prefix",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "CRON_TZ=Europe/Zurich 0 0 * * *",
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "invalid value: TZ and CRON_TZ are not supported in schedule",
			Paths:   []string{"spec.schedule"},
		},
	}, {
		name: "cloudEventSink missing scheme",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule:       "* * * * *",
				CloudEventSink: &apis.URL{Host: "example.com"},
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: &apis.FieldError{
			Message: "missing field(s)",
			Paths:   []string{"spec.cloudEventSink.scheme"},
		},
	}, {
		name: "cloudEventSink invalid scheme",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule:       "* * * * *",
				CloudEventSink: &apis.URL{Scheme: "ftp", Host: "example.com"},
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: apis.ErrInvalidValue("ftp", "spec.cloudEventSink.scheme"),
	}, {
		name: "valid template with https cloudEventSink",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule:       "0 0 * * *",
				CloudEventSink: &apis.URL{Scheme: "https", Host: "example.com"},
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: nil,
	}, {
		name: "valid template with triggerTemplate ref",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				Ref:      ptr.String("my-trigger-template"),
			},
		},
		want: nil,
	}, {
		name: "both ref and resourcetemplates specified",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				Ref:      ptr.String("my-trigger-template"),
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: apis.ErrMultipleOneOf("spec.ref", "spec.params", "spec.resourcetemplates"),
	}, {
		name: "empty ref with resourcetemplates",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				Ref:      ptr.String(""),
				TriggerTemplateSpec: v1alpha1.TriggerTemplateSpec{
					ResourceTemplates: []v1alpha1.TriggerResourceTemplate{{
						RawExtension: simpleResourceScheduledTemplate(t),
					}},
				},
			},
		},
		want: apis.ErrMultipleOneOf("spec.ref", "spec.params", "spec.resourcetemplates"),
	}, {
		name: "empty ref without inline template",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule: "* * * * *",
				Ref:      ptr.String(""),
			},
		},
		want: apis.ErrMissingField("spec.ref"),
	}, {
		name: "valid template with serviceAccountName",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule:           "* * * * *",
				ServiceAccountName: "tekton-triggers-sa",
				Ref:                ptr.String("my-trigger-template"),
			},
		},
		want: nil,
	}, {
		name: "whitespace-only serviceAccountName",
		template: &v1alpha1.ScheduledTemplate{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "tt",
				Namespace: "foo",
			},
			Spec: v1alpha1.ScheduledTemplateSpec{
				Schedule:           "* * * * *",
				ServiceAccountName: "   ",
				Ref:                ptr.String("my-trigger-template"),
			},
		},
		want: apis.ErrInvalidValue("   ", "spec.serviceAccountName"),
	}}

	for _, tc := range tcs {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.template.Validate(context.Background())
			if d := cmp.Diff(got.Error(), tc.want.Error()); d != "" {
				t.Errorf("ScheduledTemplate Validation failed: %s", d)
			}
		})
	}
}

// Status writes must not be rejected because of a spec that was stored before
// validation became stricter; otherwise the controller cannot report the problem.
func TestScheduledTemplateValidate_StatusUpdateSkipsSpec(t *testing.T) {
	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{Name: "tt", Namespace: "foo"},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule: "TZ=UTC 0 0 * * *",
			Ref:      ptr.String("my-trigger-template"),
		},
	}
	if err := st.Validate(apis.WithinSubResourceUpdate(context.Background(), st, "status")); err != nil {
		t.Errorf("Validate() on status update = %v, want nil", err)
	}
	if err := st.Validate(apis.WithinUpdate(context.Background(), st)); err == nil {
		t.Error("Validate() on spec update = nil, want TZ error")
	}
}
