# 🚢 Deployment

> [!TIP]
> 📌 Use a fixed version in production, not `latest`. The versions are in the
> [releases](https://github.com/slashdevops/aws_cloudwatch_exporter/releases).

## 🐳 Containers

The image has `amd64` and `arm64`, and runs as the user `nobody` (65534).

```bash
docker run -d --name cloudwatch-exporter -p 127.0.0.1:9690:9690 \
    -e AWS_REGION -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_SESSION_TOKEN \
    -v "$PWD/metrics.yaml:/config/metrics.yaml:ro" \
    slashdevops/aws-cloudwatch-exporter:v0.1.1 \
    server start --address 0.0.0.0 --metricsFiles /config/metrics.yaml
```

- 🌐 `--address 0.0.0.0` is necessary: the default, `127.0.0.1`, is only reachable from inside the container.
- 💚 The image has a health check on the port 9690. If you change `--port`, add `-e PORT=<port>`.

To use the profiles in your `~/.aws`, run it with your user, because the files are not readable for others:

```bash
docker run --rm -p 127.0.0.1:9690:9690 \
    --user "$(id -u):$(id -g)" \
    -e AWS_PROFILE=my-profile \
    -v "$HOME/.aws:/home/nobody/.aws:ro" \
    -v "$PWD/metrics.yaml:/config/metrics.yaml:ro" \
    slashdevops/aws-cloudwatch-exporter:v0.1.1 \
    server start --address 0.0.0.0 --metricsFiles /config/metrics.yaml
```

For Compose with Prometheus, see [Getting started](getting-started.md).

## ☸️ Kubernetes

This example is for EKS with an [IAM role for the service account](aws-credentials.md#%EF%B8%8F-eks). Change the role
ARN, the region and the metrics.

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: cloudwatch-exporter
  annotations:
    eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/cloudwatch-exporter
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: cloudwatch-exporter
data:
  metrics.yaml: |
    MetricDataQueries:
      - Id: asg_cpu
        MetricStat:
          Metric:
            Namespace: AWS/EC2
            MetricName: CPUUtilization
            Dimensions:
              - Name: AutoScalingGroupName
                Value: my-asg
          Stat: Average
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cloudwatch-exporter
  labels:
    app: cloudwatch-exporter
spec:
  replicas: 1 # each replica that Prometheus scrapes costs money
  selector:
    matchLabels:
      app: cloudwatch-exporter
  template:
    metadata:
      labels:
        app: cloudwatch-exporter
    spec:
      serviceAccountName: cloudwatch-exporter
      securityContext:
        runAsNonRoot: true
        runAsUser: 65534
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: exporter
          image: docker.io/slashdevops/aws-cloudwatch-exporter:v0.1.1
          args: ["server", "start"]
          env:
            - name: AWS_REGION
              value: eu-west-1
            - name: SERVER_ADDRESS
              value: 0.0.0.0
            - name: SERVER_LOGFORMAT
              value: json
            - name: APPLICATION_METRICSFILES
              value: /config/metrics.yaml
          ports:
            - name: metrics
              containerPort: 9690
          livenessProbe:
            httpGet:
              path: /health
              port: metrics
          readinessProbe:
            httpGet:
              path: /health
              port: metrics
          resources:
            requests:
              cpu: 10m
              memory: 32Mi
            limits:
              memory: 128Mi
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: ["ALL"]
          volumeMounts:
            - name: config
              mountPath: /config
              readOnly: true
      volumes:
        - name: config
          configMap:
            name: cloudwatch-exporter
---
apiVersion: v1
kind: Service
metadata:
  name: cloudwatch-exporter
  labels:
    app: cloudwatch-exporter
spec:
  selector:
    app: cloudwatch-exporter
  ports:
    - name: metrics
      port: 9690
      targetPort: metrics
```

🔄 The exporter reads its files only when it starts. After you change the ConfigMap:

```bash
kubectl rollout restart deployment/cloudwatch-exporter
```

With the [Prometheus Operator](https://prometheus-operator.dev/), this scrapes it:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: cloudwatch-exporter
spec:
  selector:
    matchLabels:
      app: cloudwatch-exporter
  endpoints:
    - port: metrics
      interval: 1m
      scrapeTimeout: 30s
      honorTimestamps: false
```

> [!CAUTION]
> 💸 Do not use `/metrics` in the probes. Each one would be a paid request to AWS. `/health` is free.

## 🐧 Linux with systemd

Download the binary for your machine, and check it:

```bash
VERSION=v0.1.1
FILE=aws_cloudwatch_exporter-linux-amd64
URL=https://github.com/slashdevops/aws_cloudwatch_exporter/releases/download

curl -fLO "$URL/$VERSION/$FILE.zip"
curl -fLO "$URL/$VERSION/$FILE.zip.sha256"
sha256sum -c "$FILE.zip.sha256"
unzip "$FILE.zip"
sudo install -m 755 "$FILE" /usr/local/bin/aws_cloudwatch_exporter
```

Put `server.yaml` and `metrics.yaml` in `/etc/aws_cloudwatch_exporter/`, and create
`/etc/systemd/system/aws_cloudwatch_exporter.service`:

```ini
[Unit]
Description=AWS CloudWatch exporter for Prometheus
Wants=network-online.target
After=network-online.target

[Service]
Environment=AWS_REGION=eu-west-1
ExecStart=/usr/local/bin/aws_cloudwatch_exporter server start
WorkingDirectory=/etc/aws_cloudwatch_exporter
DynamicUser=yes
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now aws_cloudwatch_exporter
curl http://localhost:9690/health
```

🔐 On EC2 the credentials come from the instance profile.

## 🔏 Verify a download

The zip files are signed by the release workflow. This proves that a file comes from this repository:

```bash
gh attestation verify aws_cloudwatch_exporter-linux-amd64.zip --repo slashdevops/aws_cloudwatch_exporter
```

## 🧩 More than one exporter

Each exporter has one region, one account and up to 500 metrics. Run one more for each:

- 🌍 **Region**: a different `AWS_REGION`
- 🏢 **Account**: a different [role to assume](aws-credentials.md#-assume-a-role)
- 📦 **More than 500 metrics**: split the metrics files

Add a label to each one in Prometheus, to know where a metric comes from:

```yaml
scrape_configs:
  - job_name: aws_cloudwatch
    scrape_interval: 1m
    scrape_timeout: 30s
    honor_timestamps: false
    static_configs:
      - targets: ["exporter-ireland:9690"]
        labels:
          region: eu-west-1
      - targets: ["exporter-virginia:9690"]
        labels:
          region: us-east-1
```
