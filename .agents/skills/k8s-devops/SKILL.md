---
name: k8s-devops
description: DevOps, Kubernetes (Docker Desktop & Rancher RKE2), Docker build, HPA auto-scaling, and load-testing standards for qlnt-platform. Use when deploying, scaling, debugging pods, or running load tests.
---

# Kubernetes & DevOps Standards (`qlnt-platform`)

## 1. Environments & Contexts
- **Local Testing:** Docker Desktop Kubernetes (`kubectl config use-context docker-desktop`), `imagePullPolicy: IfNotPresent`.
- **Team / Production Cluster:** **Rancher RKE2** — push images to a container registry (Docker Hub / `ghcr.io`), update `image:` in `k8s/services/*.yaml`, and expose `api-gateway` via RKE2 Ingress or `NodePort` if no `LoadBalancer` is provisioned.

## 2. Docker & Kubernetes Rules
- Never use `REDIS_PORT` or other K8s Service-colliding env var names in Spring `application.yml` (use `APP_REDIS_PORT` instead).
- Every scalable `Deployment` must define `resources.requests.cpu` and `resources.limits.cpu` before attaching a `HorizontalPodAutoscaler` (`autoscaling/v2`).
- Verify `kubectl top pods` works (`metrics-server` running) before running HPA load tests.

## 3. Common Verification Commands
- Check pods: `kubectl get pods`
- Check HPA: `kubectl get hpa -w`
- Check logs: `kubectl logs -l app=<service-name> --tail=50`
- Apply all manifests: `kubectl apply -f k8s/base/ -f k8s/services/`
