# Proposal: Kubernetes Load Testing & Auto-Scaling (HPA)

## Why

The `qlnt-platform` microservices are running on Kubernetes (`docker-desktop` locally, targeting Rancher RKE2). To fulfill the Cloud Service assignment requirements (spiky traffic simulation and automatic elastic scaling), we need to configure Kubernetes `HorizontalPodAutoscaler` (HPA) and provide repeatable load-testing scripts.

## What Changes

- **Add CPU/Memory resource requests & limits** to `k8s/services/*.yaml` so Kubernetes `metrics-server` can compute CPU utilization percentages.
- **Add `HorizontalPodAutoscaler` (HPA)** manifests (`k8s/autoscaling/hpa.yaml`) for `api-gateway`, `orchestrator-service`, and `apartment-service` (`minReplicas: 1`, `maxReplicas: 4`, target CPU `70%`).
- **Add Load Test scripts** (`loadtest/k6-script.js` and/or PowerShell load generator) targeting `http://localhost:9090/api/...` through `api-gateway`.

## Capabilities

### New Capabilities
- `autoscaling`: Automatic Pod scale-out under high CPU load and scale-in when traffic subsides, verified via load testing.

### Modified Capabilities
- None.
