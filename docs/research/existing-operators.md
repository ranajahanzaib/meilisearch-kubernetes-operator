# Existing operators research

Investigated 2026-12-20 via OperatorHub, its [community catalog](https://github.com/k8s-operatorhub/community-operators), GitHub repository search, Artifact Hub and the official Meilisearch organization.

| Implementation                                                                     | Evidence                                                                       | Assessment                                                                                                                                              |
| ---------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [Official Kubernetes chart](https://github.com/meilisearch/meilisearch-kubernetes) | MIT; releases active, chart 0.42.0 documents Meilisearch v1.56.0 compatibility | Helm and manifests, probes and storage; no demonstrated guarded upgrade, restore or rotation controller. Kubernetes version guarantees not established. |
| [Community charm](https://github.com/marceloneppel/meilisearch-k8s-operator)       | Apache-2.0; last pushed 2022-10-03                                             | Juju charm. Modern Kubernetes compatibility, CRD maturity and lifecycle safeguards unverified.                                                          |
| [Navique AI Core](https://operatorhub.io/operator/navique-ai-core-operator)        | OperatorHub lists a Meilisearch instance as a component                        | Broader application operator; comprehensive independent Meilisearch backup, credential and upgrade coverage not established.                            |

[Artifact Hub](https://artifacthub.io/packages/helm/meilisearch-kubernetes/meilisearch) lists the official chart. Available catalog evidence does not establish the absence of other dedicated operators. Search results are not exhaustive.

A dedicated lifecycle controller is justified by the missing demonstrated operation state machines and safety gates. Recheck catalog and project capabilities before release.
