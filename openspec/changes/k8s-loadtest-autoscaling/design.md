# Design: Kubernetes HPA & Load Testing

## Architecture

```text
[Load Test (k6 / JMeter)] ---> [api-gateway:9090] ---> [Target Service Pods (1..4)]
                                                                ^
                                                                |
                                                     [K8s HPA + Metrics Server]
```

## Decisions
- **Metrics Server**: Required for `HorizontalPodAutoscaler` (`autoscaling/v2`). On Docker Desktop Kubernetes, install `metrics-server` with `--kubelet-insecure-tls` if not already present.
- **Target Threshold**: `averageUtilization: 70` with `requests.cpu: 100m` and `limits.cpu: 500m` so a modest local load test triggers scale-out reliably without starving the host machine.
- **Load Target**: Hit `http://localhost:9090/api/apartments` or `http://localhost:9090/api/user/apartment-detail?apartmentNumber=101` via `api-gateway`.
