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
	"fmt"

	"github.com/tektoncd/triggers/pkg/apis/config"
	"github.com/tektoncd/triggers/pkg/apis/triggers/contexts"
	"github.com/tektoncd/triggers/pkg/apis/triggers/v1alpha1"
	scheduledtemplatereconciler "github.com/tektoncd/triggers/pkg/client/injection/reconciler/triggers/v1alpha1/scheduledtemplate"
	"github.com/tektoncd/triggers/pkg/reconciler/scheduledtemplate/resources"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"
	batchlisters "k8s.io/client-go/listers/batch/v1"
	"knative.dev/pkg/logging"
	pkgreconciler "knative.dev/pkg/reconciler"
)

const (
	// ControllerName is the name of the ScheduledTemplate controller.
	ControllerName = "ScheduledTemplate"

	// DefaultImage is the CronJob runner image used when not overridden.
	DefaultImage = "override-with-cronrunner:latest"
)

// Reconciler implements controller.Reconciler for ScheduledTemplate resources.
type Reconciler struct {
	KubeClientSet kubernetes.Interface
	CronJobLister batchlisters.CronJobLister
	JobLister     batchlisters.JobLister
	Image         string
}

var _ scheduledtemplatereconciler.Interface = (*Reconciler)(nil)

// ReconcileKind compares the actual state with the desired, and attempts to
// converge the two.
func (r *Reconciler) ReconcileKind(ctx context.Context, st *v1alpha1.ScheduledTemplate) pkgreconciler.Event {
	st.Status.InitializeConditions()
	st.SetDefaults(contexts.WithUpgradeViaDefaulting(ctx))

	cronJobName := resources.CronJobName(st.Name)
	st.Status.CronJobName = cronJobName

	desired := resources.MakeCronJob(st, r.Image, config.FromContextOrDefaults(ctx).Defaults)

	// cronJob is the owned CronJob, whose Jobs are the runs of st.
	var cronJob *batchv1.CronJob
	existing, err := r.CronJobLister.CronJobs(st.Namespace).Get(cronJobName)
	switch {
	case err == nil:
		if !metav1.IsControlledBy(existing, st) {
			ownerErr := fmt.Errorf("CronJob %s/%s exists but is not controlled by ScheduledTemplate %s (uid=%s)",
				st.Namespace, cronJobName, st.Name, st.UID)
			logging.FromContext(ctx).Error(ownerErr)
			st.Status.SetExistsCondition(v1alpha1.CronJobExists, ownerErr)
			st.Status.SetReadyCondition()
			return ownerErr
		}

		cronJob = existing
		st.Status.SetExistsCondition(v1alpha1.CronJobExists, nil)
		r.syncStatusFromCronJob(st, existing)

		if cronJobNeedsUpdate(existing, desired) {
			updated := applyOwnedCronJobFields(existing, desired)
			if _, err := r.KubeClientSet.BatchV1().CronJobs(st.Namespace).Update(ctx, updated, metav1.UpdateOptions{}); err != nil {
				logging.FromContext(ctx).Errorf("Error updating CronJob %s/%s: %v", st.Namespace, cronJobName, err)
				st.Status.SetExistsCondition(v1alpha1.CronJobExists, err)
				st.Status.SetReadyCondition()
				return err
			}
			logging.FromContext(ctx).Infof("Updated CronJob %s in Namespace %s", cronJobName, st.Namespace)
		}

	case apierrors.IsNotFound(err):
		created, createErr := r.KubeClientSet.BatchV1().CronJobs(st.Namespace).Create(ctx, desired, metav1.CreateOptions{})
		st.Status.SetExistsCondition(v1alpha1.CronJobExists, createErr)
		if createErr != nil {
			logging.FromContext(ctx).Errorf("Error creating CronJob %s/%s: %v", st.Namespace, cronJobName, createErr)
			st.Status.SetReadyCondition()
			return createErr
		}
		cronJob = created
		r.syncStatusFromCronJob(st, created)
		logging.FromContext(ctx).Infof("Created CronJob %s in Namespace %s", cronJobName, st.Namespace)

	default:
		logging.FromContext(ctx).Error(err)
		st.Status.SetExistsCondition(v1alpha1.CronJobExists, err)
		st.Status.SetReadyCondition()
		return err
	}

	r.syncLastRunFromJobs(ctx, st, cronJob)

	st.Status.ObservedGeneration = st.Generation
	st.Status.SetReadyCondition()
	return nil
}

// syncLastRunFromJobs reports the outcome of the most recent runner Job in
// the LastRunSucceeded condition, and advances LastFailedTime from any failed
// Job still retained by the CronJob history limits. Only Jobs owned by cronJob
// count: Jobs of a deleted ScheduledTemplate with the same name can outlive it.
func (r *Reconciler) syncLastRunFromJobs(ctx context.Context, st *v1alpha1.ScheduledTemplate, cronJob *batchv1.CronJob) {
	if r.JobLister == nil {
		return
	}
	allJobs, err := r.JobLister.Jobs(st.Namespace).List(labels.SelectorFromSet(labels.Set{
		resources.LabelScheduledTemplate: st.Name,
	}))
	if err != nil {
		logging.FromContext(ctx).Errorf("Error listing Jobs for ScheduledTemplate %s/%s: %v", st.Namespace, st.Name, err)
		return
	}

	var jobs []*batchv1.Job
	var latest *batchv1.Job
	for _, j := range allJobs {
		if !isOwnedBy(j, cronJob) {
			continue
		}
		jobs = append(jobs, j)
		if latest == nil || jobIsNewer(j, latest) {
			latest = j
		}
	}
	for _, j := range jobs {
		if failed := jobCondition(j, batchv1.JobFailed); failed != nil && j != latest {
			// Older failures only advance LastFailedTime; the condition reflects
			// the latest run, set below.
			if st.Status.LastFailedTime == nil || st.Status.LastFailedTime.Before(&failed.LastTransitionTime) {
				t := failed.LastTransitionTime
				st.Status.LastFailedTime = &t
			}
		}
	}

	// Jobs can be removed by history limits or by hand. Keep the recorded
	// outcome rather than reporting an older run as the latest one.
	if latest == nil || (st.Status.LastRunTime != nil && latest.CreationTimestamp.Before(st.Status.LastRunTime)) {
		if c := st.Status.GetCondition(v1alpha1.LastRunSucceeded); c != nil && c.IsUnknown() {
			st.Status.MarkLastRunNotFound()
		}
		return
	}
	st.Status.LastRunTime = latest.CreationTimestamp.DeepCopy()

	if failed := jobCondition(latest, batchv1.JobFailed); failed != nil {
		st.Status.MarkLastRunFailed(latest.Name, failed.Reason, failed.Message, failed.LastTransitionTime)
		return
	}
	if jobCondition(latest, batchv1.JobComplete) != nil {
		st.Status.MarkLastRunSucceeded(latest.Name)
		return
	}
	st.Status.MarkLastRunRunning(latest.Name)
}

// isOwnedBy reports whether cronJob is an owner of j. The controller flag is
// not required, so Jobs created by hand from the CronJob count as runs too.
func isOwnedBy(j *batchv1.Job, cronJob *batchv1.CronJob) bool {
	for _, ref := range j.OwnerReferences {
		if ref.UID == cronJob.UID {
			return true
		}
	}
	return false
}

// jobIsNewer orders Jobs by creation time, then by name for a stable result.
func jobIsNewer(a, b *batchv1.Job) bool {
	if !a.CreationTimestamp.Equal(&b.CreationTimestamp) {
		return b.CreationTimestamp.Before(&a.CreationTimestamp)
	}
	return a.Name > b.Name
}

// jobCondition returns the Job condition of type t when its status is True.
func jobCondition(j *batchv1.Job, t batchv1.JobConditionType) *batchv1.JobCondition {
	for i := range j.Status.Conditions {
		if c := &j.Status.Conditions[i]; c.Type == t && c.Status == corev1.ConditionTrue {
			return c
		}
	}
	return nil
}

// cronJobNeedsUpdate reports whether controller-owned fields differ.
// It ignores Kubernetes-defaulted PodSpec fields (imagePullPolicy, dnsPolicy, etc.)
// so a defaulted CronJob does not look like drift.
func cronJobNeedsUpdate(existing, desired *batchv1.CronJob) bool {
	if !equality.Semantic.DeepEqual(existing.Labels, desired.Labels) {
		return true
	}
	if existing.Spec.Schedule != desired.Spec.Schedule {
		return true
	}
	if existing.Spec.ConcurrencyPolicy != desired.Spec.ConcurrencyPolicy {
		return true
	}
	if !equality.Semantic.DeepEqual(existing.Spec.JobTemplate.Spec.ActiveDeadlineSeconds, desired.Spec.JobTemplate.Spec.ActiveDeadlineSeconds) {
		return true
	}
	if !equality.Semantic.DeepEqual(existing.Spec.JobTemplate.Spec.BackoffLimit, desired.Spec.JobTemplate.Spec.BackoffLimit) {
		return true
	}
	return !equality.Semantic.DeepEqual(ownedPodSpec(existing), ownedPodSpec(desired))
}

// ownedPodSpec extracts the PodSpec fields this controller manages.
func ownedPodSpec(cj *batchv1.CronJob) corev1.PodSpec {
	ps := cj.Spec.JobTemplate.Spec.Template.Spec
	out := corev1.PodSpec{
		ServiceAccountName: ps.ServiceAccountName,
		RestartPolicy:      ps.RestartPolicy,
		SecurityContext:    ps.SecurityContext.DeepCopy(),
	}
	if len(ps.Containers) == 0 {
		return out
	}
	c := ps.Containers[0]
	out.Containers = []corev1.Container{{
		Name:            c.Name,
		Image:           c.Image,
		Env:             append([]corev1.EnvVar(nil), c.Env...),
		SecurityContext: c.SecurityContext.DeepCopy(),
	}}
	return out
}

// applyOwnedCronJobFields copies controller-owned fields onto existing without
// replacing the full CronJobSpec (preserves suspend, history limits, etc.).
func applyOwnedCronJobFields(existing, desired *batchv1.CronJob) *batchv1.CronJob {
	updated := existing.DeepCopy()
	updated.Labels = desired.Labels
	updated.OwnerReferences = desired.OwnerReferences
	updated.Spec.Schedule = desired.Spec.Schedule
	updated.Spec.ConcurrencyPolicy = desired.Spec.ConcurrencyPolicy
	updated.Spec.JobTemplate.Spec.ActiveDeadlineSeconds = desired.Spec.JobTemplate.Spec.ActiveDeadlineSeconds
	updated.Spec.JobTemplate.ObjectMeta.Labels = desired.Spec.JobTemplate.ObjectMeta.Labels
	updated.Spec.JobTemplate.Spec.BackoffLimit = desired.Spec.JobTemplate.Spec.BackoffLimit
	updated.Spec.JobTemplate.Spec.Template.ObjectMeta.Labels = desired.Spec.JobTemplate.Spec.Template.ObjectMeta.Labels

	pod := &updated.Spec.JobTemplate.Spec.Template.Spec
	desiredPod := desired.Spec.JobTemplate.Spec.Template.Spec
	pod.ServiceAccountName = desiredPod.ServiceAccountName
	pod.RestartPolicy = desiredPod.RestartPolicy
	pod.SecurityContext = desiredPod.SecurityContext.DeepCopy()

	if len(desiredPod.Containers) > 0 {
		desiredC := desiredPod.Containers[0]
		if len(pod.Containers) == 0 {
			pod.Containers = []corev1.Container{{}}
		}
		pod.Containers[0].Name = desiredC.Name
		pod.Containers[0].Image = desiredC.Image
		pod.Containers[0].Env = append([]corev1.EnvVar(nil), desiredC.Env...)
		pod.Containers[0].SecurityContext = desiredC.SecurityContext.DeepCopy()
	}
	return updated
}

func (r *Reconciler) syncStatusFromCronJob(st *v1alpha1.ScheduledTemplate, cj *batchv1.CronJob) {
	if cj.Status.LastScheduleTime != nil {
		st.Status.LastScheduleTime = cj.Status.LastScheduleTime.DeepCopy()
	}
	if cj.Status.LastSuccessfulTime != nil {
		st.Status.LastSuccessfulTime = cj.Status.LastSuccessfulTime.DeepCopy()
	}
	if cj.Status.Active != nil {
		st.Status.Active = append([]corev1.ObjectReference(nil), cj.Status.Active...)
	} else {
		st.Status.Active = nil
	}
}
