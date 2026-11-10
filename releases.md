# Tekton Triggers Releases

## Release Frequency

Tekton Triggers follows the Tekton community [release policy][release-policy]
as follows:

- Versions are numbered according to semantic versioning: `vX.Y.Z`
- A new minor release is produced every quarter
- Every minor release is a [long term support (LTS)](https://github.com/tektoncd/community/blob/main/releases.md#support-policy)
  release, supported for approximately 1 year
    - LTS releases usually take place in February, May, August and November every year
    - The first Tekton Triggers LTS release was **v0.22.0** in October 2022
    - The exact release date may vary, depending on week-ends and readiness

Tekton Triggers produces nightly builds, publicly available on
`gcr.io/tekton-nightly`. 

### Transition Process

Before release v0.22 Tekton Triggers has worked on the basis of an undocumented
support period of four months, which will be maintained for the release v0.21.

## Release Process

Tekton Triggers releases are made of YAML manifests and container images.
Manifests are published to cloud object-storage as well as
[GitHub][tekton-triggers-releases]. Container images are signed by
[Sigstore][sigstore] via [Tekton Chains][tekton-chains]; signatures can be
verified through the [public key][chains-public-key] hosted by the Tekton Chains
project.

Releases are automated using [Pipelines-as-Code][pac]. The release PipelineRuns
are defined in the [`.tekton/`][tekton-dir] directory and triggered automatically
on release branch creation (initial releases) or via a weekly cron /
manual `workflow_dispatch` (patch releases).

Further documentation available:

- The Tekton Triggers [release cheat sheet][tekton-releases-docs]
- [Installing Tekton][tekton-installation]
- Standard for [release notes][release-notes-standards]

## Release

### v0.38 (LTS)

- **Latest Release**: [v0.38.0][v0-38-0] (2026-11-09) ([docs][v0-38-0-docs], [examples][v0-38-0-examples])
- **Initial Release**: [v0.38.0][v0-38-0] (2026-11-09)
- **End of Life**: 2027-11-09
- **Patch Releases**: [v0.38.0][v0-38-0]

### v0.37 (LTS)

- **Latest Release**: [v0.37.3][v0-37-3] (2026-11-09) ([docs][v0-37-3-docs], [examples][v0-37-3-examples])
- **Initial Release**: [v0.37.0][v0-37-0] (2026-08-06)
- **End of Life**: 2027-08-06
- **Patch Releases**: [v0.37.0][v0-37-0], [v0.37.1][v0-37-1], [v0.37.2][v0-37-2], [v0.37.3][v0-37-3]

### v0.36 (LTS)

- **Latest Release**: [v0.36.5][v0-36-5] (2026-10-22) ([docs][v0-36-5-docs], [examples][v0-36-5-examples])
- **Initial Release**: [v0.36.0][v0-36-0] (2026-05-26)
- **End of Life**: 2027-05-26
- **Patch Releases**: [v0.36.0][v0-36-0], [v0.36.1][v0-36-1], [v0.36.3][v0-36-3], [v0.36.4][v0-36-4], [v0.36.5][v0-36-5]

### v0.35 (LTS)

- **Latest Release**: [v0.35.3][v0-35-3] (2026-10-09) ([docs][v0-35-3-docs], [examples][v0-35-3-examples])
- **Initial Release**: [v0.35.0][v0-35-0] (2026-02-13)
- **End of Life**: 2027-02-13
- **Patch Releases**: [v0.35.0][v0-35-0], [v0.35.1][v0-35-1], [v0.35.3][v0-35-3]

### Required Kubernetes Version

- Starting from the v0.23.x release of Triggers: **Kubernetes version 1.24 or later**
- Starting from the v0.22.x release of Triggers: **Kubernetes version 1.23 or later**
- Starting from the v0.21.x release of Triggers: **Kubernetes version 1.22 or later**

## End of Life Releases

Older releases are EOL and available on [GitHub][tekton-triggers-releases].

[release-policy]: https://github.com/tektoncd/community/blob/main/releases.md
[sigstore]: https://sigstore.dev
[tekton-chains]: https://github.com/tektoncd/chains
[tekton-triggers-releases]: https://github.com/tektoncd/triggers/releases
[chains-public-key]: https://github.com/tektoncd/chains/blob/main/tekton.pub
[tekton-releases-docs]: tekton/release-cheat-sheet.md
[tekton-installation]: docs/install.md
[release-notes-standards]:
    https://github.com/tektoncd/community/blob/main/standards.md#release-notes
[pac]: https://pipelinesascode.com
[tekton-dir]: .tekton/

[v0-35-0]: https://github.com/tektoncd/triggers/releases/tag/v0.35.0
[v0-35-1]: https://github.com/tektoncd/triggers/releases/tag/v0.35.1
[v0-35-3]: https://github.com/tektoncd/triggers/releases/tag/v0.35.3
[v0-35-3-docs]: https://github.com/tektoncd/triggers/tree/v0.35.3/docs#tekton-triggers
[v0-35-3-examples]: https://github.com/tektoncd/triggers/tree/v0.35.3/examples#triggers-examples
[v0-36-0]: https://github.com/tektoncd/triggers/releases/tag/v0.36.0
[v0-36-1]: https://github.com/tektoncd/triggers/releases/tag/v0.36.1
[v0-36-3]: https://github.com/tektoncd/triggers/releases/tag/v0.36.3
[v0-36-4]: https://github.com/tektoncd/triggers/releases/tag/v0.36.4
[v0-36-5]: https://github.com/tektoncd/triggers/releases/tag/v0.36.5
[v0-36-5-docs]: https://github.com/tektoncd/triggers/tree/v0.36.5/docs#tekton-triggers
[v0-36-5-examples]: https://github.com/tektoncd/triggers/tree/v0.36.5/examples#triggers-examples
[v0-37-0]: https://github.com/tektoncd/triggers/releases/tag/v0.37.0
[v0-37-1]: https://github.com/tektoncd/triggers/releases/tag/v0.37.1
[v0-37-2]: https://github.com/tektoncd/triggers/releases/tag/v0.37.2
[v0-37-3]: https://github.com/tektoncd/triggers/releases/tag/v0.37.3
[v0-37-3-docs]: https://github.com/tektoncd/triggers/tree/v0.37.3/docs#tekton-triggers
[v0-37-3-examples]: https://github.com/tektoncd/triggers/tree/v0.37.3/examples#triggers-examples
[v0-38-0]: https://github.com/tektoncd/triggers/releases/tag/v0.38.0
[v0-38-0-docs]: https://github.com/tektoncd/triggers/tree/v0.38.0/docs#tekton-triggers
[v0-38-0-examples]: https://github.com/tektoncd/triggers/tree/v0.38.0/examples#triggers-examples
