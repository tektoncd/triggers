/*
Copyright 2026 The Tekton Authors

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

package scheduledtemplate

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/tektoncd/triggers/pkg/apis/config"
	"github.com/tektoncd/triggers/pkg/apis/triggers/v1alpha1"
	"github.com/tektoncd/triggers/pkg/reconciler/scheduledtemplate/resources"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	batchlisters "k8s.io/client-go/listers/batch/v1"
	clienttesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/cache"
	"knative.dev/pkg/apis"
	fakekubeclient "knative.dev/pkg/client/injection/kube/client/fake"
	"knative.dev/pkg/ptr"
)

// testReconciler wraps Reconciler with a CronJob lister backed by an indexer
// that is refreshed from the fake clientset before every reconcile, mimicking
// an informer cache that has caught up with the API server.
type testReconciler struct {
	*Reconciler
	kube       kubernetes.Interface
	indexer    cache.Indexer
	jobIndexer cache.Indexer
}

func newTestReconciler(kube kubernetes.Interface) *testReconciler {
	indexer := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{cache.NamespaceIndex: cache.MetaNamespaceIndexFunc})
	jobIndexer := cache.NewIndexer(cache.MetaNamespaceKeyFunc, cache.Indexers{cache.NamespaceIndex: cache.MetaNamespaceIndexFunc})
	return &testReconciler{
		Reconciler: &Reconciler{
			KubeClientSet: kube,
			CronJobLister: batchlisters.NewCronJobLister(indexer),
			JobLister:     batchlisters.NewJobLister(jobIndexer),
			Image:         "cronrunner:test",
		},
		kube:       kube,
		indexer:    indexer,
		jobIndexer: jobIndexer,
	}
}

func (r *testReconciler) reconcile(ctx context.Context, st *v1alpha1.ScheduledTemplate) error {
	list, err := r.kube.BatchV1().CronJobs(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	objs := make([]interface{}, 0, len(list.Items))
	for i := range list.Items {
		objs = append(objs, &list.Items[i])
	}
	if err := r.indexer.Replace(objs, ""); err != nil {
		return err
	}
	jobList, err := r.kube.BatchV1().Jobs(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	// Like the real CronJob controller, make runner Jobs without an explicit
	// owner belong to the current CronJob.
	for i := range jobList.Items {
		j := &jobList.Items[i]
		if len(j.OwnerReferences) > 0 {
			continue
		}
		for _, cj := range list.Items {
			if cj.Name == "st-"+j.Labels[resources.LabelScheduledTemplate] {
				j.OwnerReferences = []metav1.OwnerReference{*metav1.NewControllerRef(&cj, batchv1.SchemeGroupVersion.WithKind("CronJob"))}
			}
		}
	}
	jobObjs := make([]interface{}, 0, len(jobList.Items))
	for i := range jobList.Items {
		jobObjs = append(jobObjs, &jobList.Items[i])
	}
	if err := r.jobIndexer.Replace(jobObjs, ""); err != nil {
		return err
	}
	return r.ReconcileKind(ctx, st)
}

func TestReconcileKind_CreateCronJob(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "daily",
			Namespace:  "default",
			UID:        "uid-1",
			Generation: 1,
		},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule: "0 0 * * *",
			Ref:      ptr.String("my-tt"),
		},
	}

	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("ReconcileKind() error = %v", err)
	}

	if st.Status.CronJobName != "st-daily" {
		t.Errorf("CronJobName = %q, want st-daily", st.Status.CronJobName)
	}
	if st.Spec.ServiceAccountName != config.DefaultServiceAccountValue {
		t.Errorf("ServiceAccountName after defaults = %q, want %q", st.Spec.ServiceAccountName, config.DefaultServiceAccountValue)
	}
	if st.Status.ObservedGeneration != 1 {
		t.Errorf("ObservedGeneration = %d, want 1", st.Status.ObservedGeneration)
	}

	cjCond := st.Status.GetCondition(v1alpha1.CronJobExists)
	if cjCond == nil || cjCond.Status != corev1.ConditionTrue {
		t.Fatalf("CronJobExists = %#v, want True", cjCond)
	}
	ready := st.Status.GetCondition(apis.ConditionReady)
	if ready == nil || ready.Status != corev1.ConditionTrue {
		t.Fatalf("Ready = %#v, want True", ready)
	}

	got, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	if got.Spec.Schedule != "0 0 * * *" {
		t.Errorf("CronJob schedule = %q, want 0 0 * * *", got.Spec.Schedule)
	}
	if len(got.OwnerReferences) != 1 || got.OwnerReferences[0].UID != "uid-1" {
		t.Errorf("OwnerReferences = %#v, want uid-1", got.OwnerReferences)
	}
}

func TestReconcileKind_UpdateSchedule(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "daily",
			Namespace:  "default",
			UID:        "uid-1",
			Generation: 1,
		},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "0 0 * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
	}
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("first ReconcileKind() error = %v", err)
	}

	st.Spec.Schedule = "*/5 * * * *"
	st.Generation = 2
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("second ReconcileKind() error = %v", err)
	}

	got, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	if got.Spec.Schedule != "*/5 * * * *" {
		t.Errorf("CronJob schedule = %q, want */5 * * * *", got.Spec.Schedule)
	}
	if st.Status.ObservedGeneration != 2 {
		t.Errorf("ObservedGeneration = %d, want 2", st.Status.ObservedGeneration)
	}
}

func TestReconcileKind_SyncLastScheduleTime(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "daily",
			Namespace: "default",
			UID:       "uid-1",
		},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "* * * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
	}
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("ReconcileKind() error = %v", err)
	}

	cj, err := kube.BatchV1().CronJobs("default").Get(ctx, resources.CronJobName(st.Name), metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	now := metav1.Now()
	success := metav1.NewTime(now.Add(time.Minute))
	cj.Status.LastScheduleTime = &now
	cj.Status.LastSuccessfulTime = &success
	cj.Status.Active = []corev1.ObjectReference{{Name: "job-1"}}
	if _, err := kube.BatchV1().CronJobs("default").UpdateStatus(ctx, cj, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("UpdateStatus: %v", err)
	}

	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("second ReconcileKind() error = %v", err)
	}
	if st.Status.LastScheduleTime == nil || !st.Status.LastScheduleTime.Equal(&now) {
		t.Errorf("LastScheduleTime = %#v, want %#v", st.Status.LastScheduleTime, now)
	}
	if st.Status.LastSuccessfulTime == nil || !st.Status.LastSuccessfulTime.Equal(&success) {
		t.Errorf("LastSuccessfulTime = %#v, want %#v", st.Status.LastSuccessfulTime, success)
	}
	if d := cmp.Diff([]corev1.ObjectReference{{Name: "job-1"}}, st.Status.Active); d != "" {
		t.Errorf("Active mismatch (-want +got):\n%s", d)
	}
}

func TestReconcileKind_RejectsUnownedCronJob(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	// Pre-create a CronJob with the expected name but a different controller.
	orphan := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "st-daily",
			Namespace: "default",
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "triggers.tekton.dev/v1alpha1",
				Kind:       "ScheduledTemplate",
				Name:       "other",
				UID:        "uid-other",
				Controller: ptr.Bool(true),
			}},
		},
		Spec: batchv1.CronJobSpec{Schedule: "0 0 * * *"},
	}
	if _, err := kube.BatchV1().CronJobs("default").Create(ctx, orphan, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Create orphan CronJob: %v", err)
	}

	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "daily",
			Namespace: "default",
			UID:       "uid-1",
		},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "*/5 * * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
	}
	if err := r.reconcile(ctx, st); err == nil {
		t.Fatal("expected error when CronJob is not controlled by this ScheduledTemplate")
	}

	cjCond := st.Status.GetCondition(v1alpha1.CronJobExists)
	if cjCond == nil || cjCond.Status != corev1.ConditionFalse {
		t.Fatalf("CronJobExists = %#v, want False", cjCond)
	}
	ready := st.Status.GetCondition(apis.ConditionReady)
	if ready == nil || ready.Status != corev1.ConditionFalse {
		t.Fatalf("Ready = %#v, want False", ready)
	}

	got, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	if got.Spec.Schedule != "0 0 * * *" {
		t.Errorf("CronJob was updated despite foreign owner; schedule = %q", got.Spec.Schedule)
	}
}

func TestReconcileKind_DefaultedCronJobNoUpdate(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "daily",
			Namespace:  "default",
			UID:        "uid-1",
			Generation: 1,
		},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "0 0 * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
	}
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("first ReconcileKind() error = %v", err)
	}

	cj, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	// Simulate Kubernetes defaulting on the CronJob pod template.
	cj.Spec.JobTemplate.Spec.Template.Spec.DNSPolicy = corev1.DNSClusterFirst
	cj.Spec.JobTemplate.Spec.Template.Spec.SchedulerName = "default-scheduler"
	cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].ImagePullPolicy = corev1.PullIfNotPresent
	cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].TerminationMessagePath = "/dev/termination-log"
	cj.Spec.JobTemplate.Spec.Template.Spec.Containers[0].TerminationMessagePolicy = corev1.TerminationMessageReadFile
	if _, err := kube.BatchV1().CronJobs("default").Update(ctx, cj, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("seed defaulted CronJob: %v", err)
	}

	kube.ClearActions()

	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("second ReconcileKind() error = %v", err)
	}

	for _, a := range kube.Actions() {
		if u, ok := a.(clienttesting.UpdateAction); ok && u.GetResource().Resource == "cronjobs" {
			t.Fatalf("unexpected CronJob update for defaulted-unchanged CronJob: %#v", a)
		}
	}
}

func TestReconcileKind_PreservesSuspendOnOwnedUpdate(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "daily",
			Namespace:  "default",
			UID:        "uid-1",
			Generation: 1,
		},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "0 0 * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
	}
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("first ReconcileKind() error = %v", err)
	}

	cj, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	cj.Spec.Suspend = ptr.Bool(true)
	if _, err := kube.BatchV1().CronJobs("default").Update(ctx, cj, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("set Suspend: %v", err)
	}

	st.Spec.Schedule = "*/5 * * * *"
	st.Generation = 2
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("second ReconcileKind() error = %v", err)
	}

	got, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	if got.Spec.Schedule != "*/5 * * * *" {
		t.Errorf("schedule = %q, want */5 * * * *", got.Spec.Schedule)
	}
	if got.Spec.Suspend == nil || !*got.Spec.Suspend {
		t.Errorf("Suspend = %v, want true (must be preserved across owned-field update)", got.Spec.Suspend)
	}
}

func TestReconcileKind_RestoresConcurrencyPolicy(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "daily",
			Namespace:  "default",
			UID:        "uid-1",
			Generation: 1,
		},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "0 0 * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
	}
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("first ReconcileKind() error = %v", err)
	}

	cj, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	cj.Spec.ConcurrencyPolicy = batchv1.AllowConcurrent
	cj.Spec.JobTemplate.Spec.ActiveDeadlineSeconds = nil
	if _, err := kube.BatchV1().CronJobs("default").Update(ctx, cj, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("drift CronJob: %v", err)
	}

	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("second ReconcileKind() error = %v", err)
	}

	got, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	if got.Spec.ConcurrencyPolicy != batchv1.ForbidConcurrent {
		t.Errorf("ConcurrencyPolicy = %q, want %q", got.Spec.ConcurrencyPolicy, batchv1.ForbidConcurrent)
	}
	if ads := got.Spec.JobTemplate.Spec.ActiveDeadlineSeconds; ads == nil || *ads != 600 {
		t.Errorf("ActiveDeadlineSeconds = %v, want 600", ads)
	}
}

func TestCronJobNeedsUpdate_IgnoresPodDefaults(t *testing.T) {
	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{Name: "daily", Namespace: "default", UID: "uid-1"},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "0 0 * * *",
			ServiceAccountName: "sa",
		},
	}
	desired := resources.MakeCronJob(st, "cronrunner:test", config.FromContextOrDefaults(context.Background()).Defaults)
	existing := desired.DeepCopy()
	existing.Spec.JobTemplate.Spec.Template.Spec.DNSPolicy = corev1.DNSClusterFirst
	existing.Spec.JobTemplate.Spec.Template.Spec.SchedulerName = "default-scheduler"
	existing.Spec.JobTemplate.Spec.Template.Spec.Containers[0].ImagePullPolicy = corev1.PullIfNotPresent

	if cronJobNeedsUpdate(existing, desired) {
		t.Fatal("defaulted PodSpec fields should not require an update")
	}

	existing.Spec.Schedule = "*/5 * * * *"
	if !cronJobNeedsUpdate(existing, desired) {
		t.Fatal("schedule drift should require an update")
	}
}

func runnerJob(name string, created time.Time, conds ...batchv1.JobCondition) *batchv1.Job {
	labels := map[string]string{resources.LabelScheduledTemplate: "daily"}
	for k, v := range resources.StaticResourceLabels {
		labels[k] = v
	}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         "default",
			Labels:            labels,
			CreationTimestamp: metav1.NewTime(created),
		},
		Status: batchv1.JobStatus{Conditions: conds},
	}
}

func jobCond(t batchv1.JobConditionType, reason, message string, at time.Time) batchv1.JobCondition {
	return batchv1.JobCondition{
		Type:               t,
		Status:             corev1.ConditionTrue,
		Reason:             reason,
		Message:            message,
		LastTransitionTime: metav1.NewTime(at),
	}
}

func TestReconcileKind_LastRunStatus(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name           string
		jobs           []*batchv1.Job
		wantStatus     corev1.ConditionStatus // "" means no condition
		wantReason     string
		wantMessage    string
		wantLastFailed *time.Time
	}{{
		name: "no runs yet",
	}, {
		name:        "latest run in progress",
		jobs:        []*batchv1.Job{runnerJob("st-daily-1", base)},
		wantStatus:  corev1.ConditionUnknown,
		wantReason:  "Running",
		wantMessage: "Job st-daily-1 is running",
	}, {
		name: "latest run completed",
		jobs: []*batchv1.Job{
			runnerJob("st-daily-1", base, jobCond(batchv1.JobComplete, "", "", base.Add(time.Minute))),
		},
		wantStatus:  corev1.ConditionTrue,
		wantReason:  "Completed",
		wantMessage: "Job st-daily-1 completed",
	}, {
		name: "latest run failed",
		jobs: []*batchv1.Job{
			runnerJob("st-daily-1", base, jobCond(batchv1.JobComplete, "", "", base.Add(time.Minute))),
			runnerJob("st-daily-2", base.Add(time.Hour),
				jobCond(batchv1.JobFailed, "DeadlineExceeded", "Job was active longer than specified deadline", base.Add(2*time.Hour))),
		},
		wantStatus:     corev1.ConditionFalse,
		wantReason:     "DeadlineExceeded",
		wantMessage:    "Job st-daily-2 failed: Job was active longer than specified deadline",
		wantLastFailed: ptrTime(base.Add(2 * time.Hour)),
	}, {
		name: "earlier failure then success",
		jobs: []*batchv1.Job{
			runnerJob("st-daily-1", base, jobCond(batchv1.JobFailed, "BackoffLimitExceeded", "Job has reached the specified backoff limit", base.Add(time.Minute))),
			runnerJob("st-daily-2", base.Add(time.Hour), jobCond(batchv1.JobComplete, "", "", base.Add(2*time.Hour))),
		},
		wantStatus:     corev1.ConditionTrue,
		wantReason:     "Completed",
		wantMessage:    "Job st-daily-2 completed",
		wantLastFailed: ptrTime(base.Add(time.Minute)),
	}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := setupFakeContext(t)
			kube := fakekubeclient.Get(ctx)
			r := newTestReconciler(kube)
			for _, j := range tc.jobs {
				if _, err := kube.BatchV1().Jobs(j.Namespace).Create(ctx, j, metav1.CreateOptions{}); err != nil {
					t.Fatalf("Create Job: %v", err)
				}
			}
			st := &v1alpha1.ScheduledTemplate{
				ObjectMeta: metav1.ObjectMeta{Name: "daily", Namespace: "default", UID: "uid-1"},
				Spec: v1alpha1.ScheduledTemplateSpec{
					Schedule:           "0 0 * * *",
					ServiceAccountName: "sa",
					Ref:                ptr.String("my-tt"),
				},
			}
			// The first reconcile creates the CronJob that owns the Jobs.
			for range 2 {
				if err := r.reconcile(ctx, st); err != nil {
					t.Fatalf("ReconcileKind() error = %v", err)
				}
			}

			cond := st.Status.GetCondition(v1alpha1.LastRunSucceeded)
			switch {
			case tc.wantStatus == "" && cond != nil:
				t.Fatalf("LastRunSucceeded = %#v, want none", cond)
			case tc.wantStatus != "" && cond == nil:
				t.Fatalf("LastRunSucceeded missing, want %s", tc.wantStatus)
			case cond != nil:
				if cond.Status != tc.wantStatus || cond.Reason != tc.wantReason || cond.Message != tc.wantMessage {
					t.Errorf("LastRunSucceeded = (%s, %q, %q), want (%s, %q, %q)",
						cond.Status, cond.Reason, cond.Message, tc.wantStatus, tc.wantReason, tc.wantMessage)
				}
			}

			switch {
			case tc.wantLastFailed == nil && st.Status.LastFailedTime != nil:
				t.Errorf("LastFailedTime = %v, want nil", st.Status.LastFailedTime)
			case tc.wantLastFailed != nil && (st.Status.LastFailedTime == nil || !st.Status.LastFailedTime.Time.Equal(*tc.wantLastFailed)):
				t.Errorf("LastFailedTime = %v, want %v", st.Status.LastFailedTime, *tc.wantLastFailed)
			}

			// A failed run is informational: Ready only reflects the CronJob.
			if ready := st.Status.GetCondition(apis.ConditionReady); ready == nil || ready.Status != corev1.ConditionTrue {
				t.Errorf("Ready = %#v, want True regardless of last run", ready)
			}
		})
	}
}

func TestReconcileKind_LastFailedTimeNotRegressed(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	recorded := metav1.NewTime(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{Name: "daily", Namespace: "default", UID: "uid-1"},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "0 0 * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
		Status: v1alpha1.ScheduledTemplateStatus{LastFailedTime: &recorded},
	}
	// An older failed Job still in history must not move LastFailedTime back.
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	j := runnerJob("st-daily-1", old, jobCond(batchv1.JobFailed, "BackoffLimitExceeded", "", old.Add(time.Minute)))
	if _, err := kube.BatchV1().Jobs("default").Create(ctx, j, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Create Job: %v", err)
	}
	for range 2 {
		if err := r.reconcile(ctx, st); err != nil {
			t.Fatalf("ReconcileKind() error = %v", err)
		}
	}
	if !st.Status.LastFailedTime.Equal(&recorded) {
		t.Errorf("LastFailedTime = %v, want %v", st.Status.LastFailedTime, recorded)
	}
}

func TestReconcileKind_TimeoutUpdatesCronJob(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)

	st := &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{Name: "daily", Namespace: "default", UID: "uid-1", Generation: 1},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "0 0 * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
	}
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("first ReconcileKind() error = %v", err)
	}
	st.Spec.Timeout = &metav1.Duration{Duration: 30 * time.Minute}
	st.Generation = 2
	if err := r.reconcile(ctx, st); err != nil {
		t.Fatalf("second ReconcileKind() error = %v", err)
	}
	got, err := kube.BatchV1().CronJobs("default").Get(ctx, "st-daily", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Get CronJob: %v", err)
	}
	if ads := got.Spec.JobTemplate.Spec.ActiveDeadlineSeconds; ads == nil || *ads != 1800 {
		t.Errorf("ActiveDeadlineSeconds = %v, want 1800", ads)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func lastRunTestTemplate() *v1alpha1.ScheduledTemplate {
	return &v1alpha1.ScheduledTemplate{
		ObjectMeta: metav1.ObjectMeta{Name: "daily", Namespace: "default", UID: "uid-1"},
		Spec: v1alpha1.ScheduledTemplateSpec{
			Schedule:           "0 0 * * *",
			ServiceAccountName: "sa",
			Ref:                ptr.String("my-tt"),
		},
	}
}

// Jobs left over from a deleted ScheduledTemplate of the same name must not be
// reported on its replacement.
func TestReconcileKind_IgnoresJobsOfPreviousCronJob(t *testing.T) {
	ctx, _ := setupFakeContext(t)
	kube := fakekubeclient.Get(ctx)
	r := newTestReconciler(kube)
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	j := runnerJob("st-daily-1", base, jobCond(batchv1.JobFailed, "BackoffLimitExceeded", "", base.Add(time.Minute)))
	j.OwnerReferences = []metav1.OwnerReference{{
		APIVersion: "batch/v1", Kind: "CronJob", Name: "st-daily", UID: "uid-old-cronjob", Controller: ptr.Bool(true),
	}}
	if _, err := kube.BatchV1().Jobs("default").Create(ctx, j, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Create Job: %v", err)
	}

	st := lastRunTestTemplate()
	for range 2 {
		if err := r.reconcile(ctx, st); err != nil {
			t.Fatalf("ReconcileKind() error = %v", err)
		}
	}
	if cond := st.Status.GetCondition(v1alpha1.LastRunSucceeded); cond != nil {
		t.Errorf("LastRunSucceeded = %#v, want none", cond)
	}
	if st.Status.LastFailedTime != nil {
		t.Errorf("LastFailedTime = %v, want nil", st.Status.LastFailedTime)
	}
}

// Removing the newest Job must not make an older run look like the latest one.
func TestReconcileKind_LastRunNotRegressedWhenJobRemoved(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		newest     *batchv1.Job
		wantStatus corev1.ConditionStatus
		wantReason string
	}{{
		name:       "failed run stays failed",
		newest:     runnerJob("st-daily-2", base.Add(time.Hour), jobCond(batchv1.JobFailed, "DeadlineExceeded", "", base.Add(2*time.Hour))),
		wantStatus: corev1.ConditionFalse,
		wantReason: "DeadlineExceeded",
	}, {
		name:       "running Job that disappears is no longer reported as running",
		newest:     runnerJob("st-daily-2", base.Add(time.Hour)),
		wantStatus: corev1.ConditionUnknown,
		wantReason: "JobNotFound",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := setupFakeContext(t)
			kube := fakekubeclient.Get(ctx)
			r := newTestReconciler(kube)
			older := runnerJob("st-daily-1", base, jobCond(batchv1.JobComplete, "", "", base.Add(time.Minute)))
			for _, j := range []*batchv1.Job{older, tc.newest} {
				if _, err := kube.BatchV1().Jobs("default").Create(ctx, j, metav1.CreateOptions{}); err != nil {
					t.Fatalf("Create Job: %v", err)
				}
			}
			st := lastRunTestTemplate()
			for range 2 {
				if err := r.reconcile(ctx, st); err != nil {
					t.Fatalf("ReconcileKind() error = %v", err)
				}
			}

			// Remove the newest Job, then every Job: the outcome must hold.
			for _, name := range []string{"st-daily-2", "st-daily-1"} {
				if err := kube.BatchV1().Jobs("default").Delete(ctx, name, metav1.DeleteOptions{}); err != nil {
					t.Fatalf("Delete Job: %v", err)
				}
				if err := r.reconcile(ctx, st); err != nil {
					t.Fatalf("ReconcileKind() error = %v", err)
				}
				cond := st.Status.GetCondition(v1alpha1.LastRunSucceeded)
				if cond == nil || cond.Status != tc.wantStatus || cond.Reason != tc.wantReason {
					t.Fatalf("after deleting %s LastRunSucceeded = %#v, want (%s, %s)", name, cond, tc.wantStatus, tc.wantReason)
				}
			}

			// A newer run takes over again.
			next := runnerJob("st-daily-3", base.Add(24*time.Hour), jobCond(batchv1.JobComplete, "", "", base.Add(25*time.Hour)))
			if _, err := kube.BatchV1().Jobs("default").Create(ctx, next, metav1.CreateOptions{}); err != nil {
				t.Fatalf("Create Job: %v", err)
			}
			if err := r.reconcile(ctx, st); err != nil {
				t.Fatalf("ReconcileKind() error = %v", err)
			}
			if cond := st.Status.GetCondition(v1alpha1.LastRunSucceeded); !cond.IsTrue() {
				t.Errorf("LastRunSucceeded after new run = %#v, want True", cond)
			}
		})
	}
}
