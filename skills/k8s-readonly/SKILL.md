---
name: k8s-readonly
description: Read-only Kubernetes triage and inspection playbook for the kubernetes-mcp server tools. Covers triage order, resource apiVersion/kind pairs, selectors, and secret safety.
---

# Kubernetes Read-Only Triage (`kubernetes-mcp`)

Use the `kubernetes-mcp` MCP tools directly (`mcp_kubernetes-mcp_*`). All tools in this set are **read-only**.

## Triage order (start narrow)

1. **Events first**: `mcp_kubernetes-mcp_events_list` with `fieldSelector="type=Warning"` (and `namespace` when known). Useful selectors: `reason=BackOff`, `reason=FailedScheduling`, `involvedObject.name=<pod>`.
2. **Pods**: Prefer `mcp_kubernetes-mcp_pods_list_in_namespace` whenever namespace is known; use `mcp_kubernetes-mcp_pods_list` only cluster-wide (with `labelSelector`/`fieldSelector`). Use `mcp_kubernetes-mcp_namespaces_list` to confirm namespaces.
3. **Pod details & logs**: `mcp_kubernetes-mcp_pods_get` for status, container names, and restarts → `mcp_kubernetes-mcp_pods_log` (`tail=100` first; `previous=true` for CrashLoopBackOff; set `container` on multi-container pods).
4. **Resource & node health**: `mcp_kubernetes-mcp_nodes_top` / `mcp_kubernetes-mcp_pods_top` first → `mcp_kubernetes-mcp_nodes_stats_summary` for disk/network/per-container/PSI pressure on a node → `mcp_kubernetes-mcp_nodes_log` (`query="kubelet"`, `tailLines=100`) for `NotReady` or kubelet errors.
5. **Other kinds**: `mcp_kubernetes-mcp_resources_list` → `mcp_kubernetes-mcp_resources_get`.

## Common `apiVersion` + `kind` pairs

| `apiVersion` | `kind` | Scope |
|---|---|---|
| `v1` | `Pod`, `Service`, `ConfigMap`, `Secret`, `PersistentVolumeClaim`, `ServiceAccount` | namespaced |
| `v1` | `Node`, `Namespace`, `PersistentVolume` | cluster (omit `namespace`) |
| `apps/v1` | `Deployment`, `StatefulSet`, `DaemonSet`, `ReplicaSet` | namespaced |
| `batch/v1` | `Job`, `CronJob` | namespaced |
| `networking.k8s.io/v1` | `Ingress`, `NetworkPolicy` | namespaced |
| `rbac.authorization.k8s.io/v1` | `Role`, `RoleBinding` (namespaced); `ClusterRole`, `ClusterRoleBinding` (cluster) | mixed |
| `storage.k8s.io/v1` | `StorageClass` | cluster (omit `namespace`) |

## Pitfalls & safety

- **CrashLoopBackOff** is a container state, not a pod phase (`status.phase` stays `Running`). Check restart counts or `events_list` with `reason=BackOff`.
- **Events expire after ~1 hour** — empty results do not prove nothing failed earlier.
- **OpenShift only**: Never call `mcp_kubernetes-mcp_projects_list` on plain Kubernetes (EKS/AKS/GKE/k3s/kind); use `mcp_kubernetes-mcp_namespaces_list`.
- **Bound outputs**: Filter by `namespace`/selectors or paginate (`limit`/`continue`). Never pass `tail=0` or `tailLines=0`. Summarize large outputs (`pods_get`, `resources_get`, `nodes_stats_summary`).
- **Metrics & RBAC**: Empty `nodes_top`/`pods_top` usually means `metrics-server` is missing/unhealthy (refreshes every 30–60s). Report `Forbidden` from `nodes_log`/`nodes_stats_summary` without workarounds.
- **Stuck `Terminating` namespaces**: Inspect remaining finalizers via `mcp_kubernetes-mcp_resources_list` in that namespace.
- **Secrets**: **NEVER decode, print, or forward `Secret` `.data` values.** Report only name, namespace, type, and key names.
