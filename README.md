# Sidecar Container for Kubernetes

A production-ready Go sidecar container using Fiber that monitors version changes and downloads files on updates.

## Features

- **Scheduler**: Runs every 1 minute to check API endpoints
- **Version Caching**: In-memory cache with thread-safe access
- **Change Detection**: Automatically detects version changes
- **File Download**: Downloads files to `/mnt/secrets` when version changes
- **REST API**: Exposes HTTP endpoints for health checks and manual triggers
- **Fiber Framework**: Lightweight and fast web framework

## Components

### Main Functions

- **CheckVersionAndDownload()**: Periodic job that:
  - Calls the monitoring API endpoint
  - Checks if the version has changed
  - Downloads the file if version changed
  - Updates the version cache

- **downloadFile()**: Downloads file from API endpoint with:
  - Query parameters: applicationName, domain, version
  - Direct file writing to `/mnt/secrets`
  - Error handling and logging

- **setupFiberRoutes()**: HTTP endpoints:
  - `GET /health` - Health check
  - `POST /trigger-check` - Manually trigger version check
  - `GET /cached-versions` - View cached versions

### Configuration

Update these variables in `main.go`:

```go
monitoringAPIURL = "http://your-api-endpoint/check"    // API that returns APIResponse
downloadAPIURL   = "http://your-api-endpoint/download"  // API that downloads files
secretsPath      = "/mnt/secrets"                        // Where files are stored
```

## API Contracts

### Monitoring API Response (required)

```json
{
  "applicationName": "string",
  "domain": "string",
  "version": "string",
  "updatedTime": "string"
}
```

### Download API

- **Method**: GET
- **Query Parameters**:
  - `applicationName` - Application name
  - `domain` - Application domain
  - `version` - Version to download
- **Response**: Binary file (streamed directly to disk)

## Building

```bash
go mod tidy
go build
```

## Running Locally

```bash
# Set API endpoints
export MONITORING_API_URL="http://localhost:8080/check"
export DOWNLOAD_API_URL="http://localhost:8080/download"

./sidecarForService
```

The sidecar will start on port 3000.

## Docker

```bash
docker build -t sidecar:latest .
docker run -p 3000:3000 -v /mnt/secrets:/mnt/secrets sidecar:latest
```

## Kubernetes Deployment

```bash
# Apply the Kubernetes manifests
kubectl apply -f kubernetes-deployment.yaml

# Check the deployment
kubectl get pods -l app=sidecar
kubectl logs -l app=sidecar

# Port forward to test
kubectl port-forward svc/sidecar-service 3000:3000

# Test endpoints
curl http://localhost:3000/health
curl http://localhost:3000/cached-versions
curl -X POST http://localhost:3000/trigger-check
```

## Configuration in Kubernetes

Update the ConfigMap in `kubernetes-deployment.yaml`:

```yaml
data:
  monitoring-api-url: "http://your-api-endpoint/check"
  download-api-url: "http://your-api-endpoint/download"
```

## Volumes

The sidecar uses an `emptyDir` volume mounted at `/mnt/secrets`. In production, you might want to use:

- **PersistentVolumeClaim**: For persistent storage
- **ConfigMap**: For shared secrets
- **Secret**: For sensitive credentials

Example with PVC:

```yaml
volumes:
- name: secrets
  persistentVolumeClaim:
    claimName: secrets-pvc
```

## Probes

The deployment includes:

- **Liveness Probe**: Checks `/health` every 10 seconds
- **Readiness Probe**: Checks `/health` every 5 seconds

## Troubleshooting

### Check logs
```bash
kubectl logs -l app=sidecar -f
```

### View cached versions
```bash
kubectl exec -it <pod-name> -- curl http://localhost:3000/cached-versions
```

### Manual trigger
```bash
kubectl exec -it <pod-name> -- curl -X POST http://localhost:3000/trigger-check
```

## Security Notes

1. Update API endpoints with proper authentication
2. Use Kubernetes Secrets for sensitive data
3. Implement RBAC for pod access
4. Use network policies to restrict traffic
5. Run with minimal privileges

## Performance Tuning

- Adjust scheduler interval: Change `@every 1m` in `initScheduler()`
- Adjust HTTP timeouts: Add timeout context to API calls
- Monitor memory usage: Profile with pprof if needed

