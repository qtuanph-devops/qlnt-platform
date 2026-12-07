# Tasks: Kubernetes Load Testing & Auto-Scaling

## 1. Metrics Server & Resource Limits
- [ ] 1.1 Verify or install Kubernetes `metrics-server` on `docker-desktop` (`kubectl top pods`).
- [ ] 1.2 Add `resources.requests.cpu` (`100m`) and `resources.limits.cpu` (`500m`) to `k8s/services/api-gateway.yaml`, `orchestrator-service.yaml`, and `apartment-service.yaml`.

## 2. Configure HPA
- [ ] 2.1 Create `k8s/autoscaling/hpa.yaml` (`autoscaling/v2`, `minReplicas: 1`, `maxReplicas: 4`, `averageUtilization: 70`).
- [ ] 2.2 Apply manifests (`kubectl apply -f k8s/services/ -f k8s/autoscaling/`) and verify `kubectl get hpa`.

## 3. Load Testing & Verification
- [ ] 3.1 Create load test script (`loadtest/k6-script.js` or PowerShell/JMeter script) targeting `http://localhost:9090/api/...`.
- [ ] 3.2 Run load test, observe scale-out (`1 -> 2+` Pods) via `kubectl get hpa -w` and `kubectl get pods -w`, then stop load and observe scale-in back to `1`.
