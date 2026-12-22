<!--
---
linkTitle: "ScheduledTemplates"
weight: 350
---
-->
# ScheduledTemplates

`ScheduledTemplate` (TEP-0128) creates Tekton (or other) resources on a cron schedule using
the same parameter and resource-template model as [`TriggerTemplate`](triggertemplates.md).

Unlike the [cron + EventListener example](../examples/v1alpha1/cron/), you do not maintain a
hand-written CronJob that POSTs to an EventListener. Applying a `ScheduledTemplate` is enough:
the Triggers controller owns a Kubernetes `CronJob` that runs the Triggers `cronrunner` on
schedule.

## Spec overview

| Field | Description |
|-------|-------------|
| `schedule` | Standard Kubernetes CronJob schedule (five fields). `TZ=` / `CRON_TZ=` prefixes are rejected, as they are by the CronJob API. |
| `serviceAccountName` | ServiceAccount for the CronJob pod (defaults to `default-service-account` from `config-defaults-triggers`, or `default`). Must be allowed to create the resources in the templates and to get the ScheduledTemplate / TriggerTemplate. |
| `ref` | Name of a namespaced `TriggerTemplate`. Mutually exclusive with inline `params` / `resourcetemplates`. |
| `params` / `resourcetemplates` | Inline TriggerTemplate-style templates (same as embedding `TriggerTemplateSpec`). |
| `cloudEventSink` | Optional `http`/`https` URL for CloudEvents after each fire. |
| `timeout` | Optional maximum duration of a single run (for example `5m`, `1h`); at least `1s`. Defaults to `10m`. See [Run behavior](#run-behavior) for the effect of `cloudEventSink`. |

## Run behavior

Each fire runs one `cronrunner` Job. The owned CronJob uses `concurrencyPolicy: Forbid`, so a
new run is skipped while the previous one is still running, and each Job is limited by
`spec.timeout` (default `10m`, set as the Job's `activeDeadlineSeconds`, rounded up to whole
seconds) so a stuck run cannot block later ones. When `cloudEventSink` is set, the Job deadline
is 10 seconds longer, to leave time for delivering the CloudEvent. Failed runs are not retried
(`backoffLimit: 0`). The controller owns these fields and restores them if the CronJob is
edited.

There are no TriggerBindings in v1alpha1: params come from template defaults (and any values
you bake into the template). Event payload substitution is not used on the schedule path.

## Status

| Field | Description |
|-------|-------------|
| `conditions` | `CronJob` (owned CronJob exists), `Ready` (the schedule is set up) and `LastRunSucceeded` (outcome of the most recent run, see below). |
| `cronJobName` | Name of the owned CronJob (`st-<name>`, truncated to Kubernetes CronJob name limits). |
| `observedGeneration` | Last reconciled generation. |
| `lastScheduleTime` / `lastSuccessfulTime` / `active` | Propagated from the owned CronJob when available. |
| `lastRunTime` | Creation time of the runner Job that `LastRunSucceeded` describes. |
| `lastFailedTime` | Last time a run failed, from the runner Jobs still kept in the CronJob history. Never moves backwards. |

`LastRunSucceeded` reflects the most recent runner Job: `True` (reason `Completed`) when it
finished, `False` when it failed, with the Job's reason (for example `BackoffLimitExceeded` or
`DeadlineExceeded`) and the Job name in the message, and `Unknown` (reason `Running`) while it
runs. It is `Unknown` with reason `JobNotFound` if the Job is removed before its outcome is
seen. It never goes back to an older run when newer Jobs are removed, and it only considers Jobs
of the current CronJob. It is absent until the first run starts. It is informational: a failed run does not
make the ScheduledTemplate `Ready=False`. Check the runner Job's Pod logs for the error:

```shell
kubectl get scheduledtemplate nightly -o jsonpath='{.status.conditions[?(@.type=="LastRunSucceeded")]}'
kubectl logs job/<job name from the message>
```

Created resources are labeled with:

- `triggers.tekton.dev/scheduledtemplate=<name>`
- `triggers.tekton.dev/triggers-eventid=<execution-id>` (per fire)

## CloudEvents

When `spec.cloudEventSink` is set, the runner sends a CloudEvent after each attempt:

| Type | When |
|------|------|
| `dev.tekton.event.triggers.scheduledtemplate.successful.v1` | All resources created |
| `dev.tekton.event.triggers.scheduledtemplate.failed.v1` | Resolve or create failed |

Payload fields include `scheduledTemplate`, `namespace`, `executionID`, and on failure `error`.

Delivery is attempted once, for at most 10 seconds, and also when a run is stopped by its timeout.
CloudEvent delivery failures are logged and do not change the Job exit code after a successful create.

## RBAC

The Triggers controller needs permission to manage `batch` `cronjobs` / `jobs` (included in
`tekton-triggers-admin`).

The CronJob pod ServiceAccount needs at least:

- `create` on the resource kinds in your templates (for example `pipelineruns`, `taskruns`)
- `get`/`list`/`watch` on `scheduledtemplates` and `triggertemplates`

> **Security note:** the CronJob pod runs as `spec.serviceAccountName`, so anyone who can
> create or edit a `ScheduledTemplate` in a namespace can create the templated resources with
> the permissions of any ServiceAccount in that namespace. This is the same trust model as
> `EventListener.spec.serviceAccountName`. Grant `scheduledtemplates` create/update only to
> users you would also trust to run Pods as those ServiceAccounts, and keep the runner
> ServiceAccount's permissions as narrow as possible.

See [`examples/v1alpha1/scheduledtemplate/`](../examples/v1alpha1/scheduledtemplate/).

## Example

```yaml
apiVersion: triggers.tekton.dev/v1alpha1
kind: ScheduledTemplate
metadata:
  name: nightly
spec:
  schedule: "0 0 * * *"
  serviceAccountName: tekton-triggers-scheduledtemplate-sa
  params:
    - name: git-revision
      default: main
  resourcetemplates:
    - apiVersion: tekton.dev/v1
      kind: PipelineRun
      metadata:
        generateName: nightly-
      spec:
        pipelineRef:
          name: build-pipeline
        params:
          - name: git-revision
            value: $(tt.params.git-revision)
```

Or reference an existing TriggerTemplate:

```yaml
spec:
  schedule: "0 * * * *"
  ref: my-trigger-template
  serviceAccountName: tekton-triggers-scheduledtemplate-sa
```

## Release notes (alpha)

- **Adds** `ScheduledTemplate` controller that owns a CronJob and creates resources on schedule via `cronrunner`.
- **Adds** optional `spec.serviceAccountName` (default from `config-defaults-triggers`) and status fields for CronJob observation.
- **Adds** optional `spec.cloudEventSink` notifications for successful/failed fires.
- **Adds** optional `spec.timeout` (default `10m`) bounding each run.
- **Adds** the `LastRunSucceeded` condition, `status.lastRunTime` and `status.lastFailedTime` reporting run outcomes.
