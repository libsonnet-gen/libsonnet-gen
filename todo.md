# TODO: Additional CRD libraries

Priority order: small/stable first, then high-impact operators.

## High priority (small, stable CRDs)

- [x] Sealed Secrets
  - repo: `bitnami-labs/sealed-secrets`
  - config: `discover` (`crdPath: helm/sealed-secrets/crds`, `groups: bitnami.com`, `versionLimit: 4`)
  - notes: `SealedSecret` CRD only; version tag matches chart release.

- [ ] Reloader *(skipped — no CRDs)*
  - repo: `stakater/Reloader`
  - notes: Watches ConfigMaps/Secrets via annotations and defines no CustomResourceDefinitions.

## Medium priority (popular operators)

- [x] OpenTelemetry Operator
  - repo: `open-telemetry/opentelemetry-operator`
  - config: `discover` (`assets: opentelemetry-operator.yaml`, `groups: opentelemetry.io`, `versionLimit: 4`)
  - notes: Uses `opentelemetry.io` API group.

- [x] Velero
  - repo: `vmware-tanzu/velero`
  - config: `discover` (`crdPath: config/crd/v1/bases`, `groups: velero.io`, `versionLimit: 4`)
  - notes: CRDs in `config/crd/v1/bases`; API group `velero.io`.

- [x] Jaeger Operator *(upstream archived)*
  - repo: `jaegertracing/jaeger-operator`
  - config: `discover` (`crdPath: config/crd/bases`, `groups: jaegertracing.io`, `versionLimit: 4`)
  - notes: API group `jaegertracing.io`. Upstream repository is archived.

- [ ] NGINX Ingress Controller *(skipped — no CRDs, upstream archived)*
  - repo: `kubernetes/ingress-nginx`
  - notes: Uses standard `networking.k8s.io/v1` Ingress and defines no CustomResourceDefinitions. Upstream repository is archived.

- [x] Kpack
  - repo: `buildpacks-community/kpack`
  - config: `discover` (`assets: release-{version}.yaml`, `groups: kpack.io`, `versionLimit: 4`)
  - notes: API group `kpack.io`.

- [x] Argo Events
  - repo: `argoproj/argo-events`
  - config: `discover` (`crdPath: manifests/base/crds`, `groups: argoproj.io`, `versionLimit: 4`)
  - notes: Follows same Argo pattern as Argo CD / Workflows.

## Lower priority / larger projects

- [ ] Linkerd *(deferred — Helm-templated CRDs)*
  - repo: `linkerd/linkerd2`
  - notes: `charts/linkerd-crds/templates` contains Helm `{{ }}` directives and needs rendering before CRD generation.

- [x] Kong Ingress Controller
  - repo: `Kong/kubernetes-configuration` (CRDs moved from `Kong/kubernetes-ingress-controller`)
  - config: `discover` (`crdPath: config/crd/ingress-controller`, `groups: configuration.konghq.com`, `versionLimit: 4`)
  - notes: API group `configuration.konghq.com`.

- [x] Rook
  - repo: `rook/rook`
  - config: `specs` (`deploy/examples/crds.yaml`, `groups: ["ceph.rook.io", "objectbucket.io"]`)
  - notes: Uses manual `specs` because `deploy/examples/` also holds ~99 example manifests.

- [x] KubeVirt
  - repo: `kubevirt/kubevirt`
  - config: `discover` (`assets: kubevirt-operator.yaml`, `groups: kubevirt.io`, `versionLimit: 4`)
  - notes: Release asset contains the `kubevirt.io` CRD.

- [x] Redis Operator (Spotahome) *(upstream archived)*
  - repo: `spotahome/redis-operator`
  - config: `discover` (`crdPath: charts/redisoperator/crds`, `groups: databases.spotahome.com`, `versionLimit: 4`)
  - notes: API group `databases.spotahome.com`. Upstream repository is archived.

- [x] MongoDB Community Operator *(upstream archived)*
  - repo: `mongodb/mongodb-kubernetes-operator`
  - config: `discover` (`crdPath: config/crd/bases`, `groups: mongodbcommunity.mongodb.com`, `versionLimit: 4`)
  - notes: API group `mongodbcommunity.mongodb.com`. Upstream repository is archived.

- [x] Kiali
  - repo: `kiali/kiali-operator`
  - config: `discover` (`crdPath: crd-docs/crd`, `groups: kiali.io`, `versionLimit: 4`)
  - notes: Often used alongside Istio.

- [x] Trivy Operator
  - repo: `aquasecurity/trivy-operator`
  - config: `discover` (`crdPath: deploy/helm/crds`, `groups: aquasecurity.github.io`, `versionLimit: 4`)
  - notes: API group `aquasecurity.github.io`.

- [x] Kubecost
  - repo: `kubecost/cost-analyzer-helm-chart`
  - config: `discover` (`crdPath: kubecost/crds`, `groups: kubecost.com`, `versionLimit: 4`)
  - notes: CRDs live in `kubecost/crds`.

- [x] Gloo Edge
  - repo: `solo-io/gloo`
  - config: `discover` (`crdPath: install/helm/gloo/crds`, `groups: solo.io`, `versionLimit: 4`)
  - notes: Covers `enterprise.gloo.solo.io`, `gateway.gloo.solo.io`, and `gateway.solo.io`.

- [ ] HAProxy Ingress *(skipped — no own CRDs)*
  - repo: `jcmoraisjr/haproxy-ingress`
  - notes: Uses standard Ingress and Gateway API CRDs (only test Gateway API CRDs exist under `tests/framework/crds`).

## Process for adding each

1. Add `libs/<name>/<name>.libsonnet-gen.json` with `discover` (or manual `specs` if needed) and `groups`.
2. Run `make libs/<name>` (or `./libsonnet-gen generate --config libs/<name>/<name>.libsonnet-gen.json`).
3. Verify generated output and `git status`.
4. Update this file to mark the item done.
