# Auto-Scaling Specification

## ADDED Requirements

### Requirement: Resource Requests and Limits
Each scalable microservice `Deployment` SHALL define `resources.requests.cpu` and `resources.limits.cpu` so `HorizontalPodAutoscaler` can evaluate CPU utilization.

#### Scenario: Metrics Server reports Pod CPU
- **WHEN** `kubectl top pods` is executed
- **THEN** CPU usage is reported for `api-gateway`, `orchestrator-service`, and `apartment-service`

### Requirement: Horizontal Pod Auto-Scaling
The system SHALL scale Pods automatically between `1` and `4` replicas based on CPU utilization (`>= 70%` scale-out, `< 70%` scale-in after cooldown).

#### Scenario: Scale-out under load test
- **WHEN** concurrent load is sent to `http://localhost:9090/api/...` pushing CPU above `70%`
- **THEN** `kubectl get hpa` shows replicas increasing from `1` up to `4`

#### Scenario: Scale-in after load stops
- **WHEN** load testing stops and CPU drops below `70%`
- **THEN** `kubectl get hpa` scales replicas back down to `1`
