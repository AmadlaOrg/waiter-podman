# waiter-podman

Container engine plugin for [waiter](https://github.com/AmadlaOrg/waiter) that manages containers via Podman.

## Usage

```bash
# Show plugin metadata
waiter-podman info

# Deploy a container from an entity file
waiter-podman deploy -f container.yaml --name myapp --port 8080

# Stop a container
waiter-podman stop myapp

# Start a stopped container
waiter-podman start myapp

# Check container status
waiter-podman status myapp
```

## Entity Format

```yaml
_type: "amadla.org/entity/container@v1.0.0"
_body:
  image: "docker.io/library/nginx:latest"
  ports:
    - container: 80
      host: 8080
  environment:
    APP_ENV: production
  volumes:
    - source: /data/html
      target: /usr/share/nginx/html
  healthcheck:
    cmd: "curl -f http://localhost/ || exit 1"
    interval: "30s"
    timeout: "10s"
    retries: 3
  resources:
    memory: "512m"
    cpus: "1.0"
```

## Build

```bash
make build    # Build for current platform
make test     # Run tests
make clean    # Remove build artifacts
```

## License

MIT
