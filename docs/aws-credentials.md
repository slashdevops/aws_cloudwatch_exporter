# 🔐 AWS credentials

## 📜 IAM policy

The exporter uses only one action. CloudWatch does not have permissions for each metric, so the resource is `*`:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": "cloudwatch:GetMetricData",
      "Resource": "*"
    }
  ]
}
```

## 🌍 Region

It is **required**, in `AWS_REGION` or in the profile. An exporter reads the metrics of one region.

## 🗝️ Where the credentials come from

The exporter uses the [default chain of the AWS SDK](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/configure-gosdk.html),
with the same variables as the AWS CLI:

```mermaid
flowchart TD
    S(["🔐 Start"]) --> P{"AWS_PROFILE?"}
    P -->|"yes"| PF["👤 That profile"]
    P -->|"no"| E{"Access keys in the<br/>environment?"}
    E -->|"yes"| EV["🌱 Environment variables"]
    E -->|"no"| O["☁️ Default profile, EKS,<br/>ECS or EC2 role"]
    PF --> R{"AWS_ROLE_ARN?"}
    EV --> R
    O --> R
    R -->|"no"| D(["✅ Use them"])
    R -->|"yes"| A(["🎭 Assume that role"])

    classDef ok fill:#e8f5e9,stroke:#43a047,color:#1b5e20
    class D,A ok
```

### 👤 A profile

```bash
AWS_PROFILE=my-profile aws_cloudwatch_exporter server start
```

It works with SSO, after `aws sso login --profile my-profile`. The session expires, so use a role for a server.

### 🌱 Environment variables

```bash
export AWS_REGION=eu-west-1
export AWS_ACCESS_KEY_ID=...
export AWS_SECRET_ACCESS_KEY=...
export AWS_SESSION_TOKEN=...   # only with temporary credentials
```

### 🎭 Assume a role

For the metrics of another account. The exporter takes its credentials, and with them assumes the role:

```bash
AWS_ROLE_ARN=arn:aws:iam::123456789012:role/cloudwatch-reader aws_cloudwatch_exporter server start
```

The role needs the policy above, and a trust policy that allows your identity to assume it. The credentials are
renewed automatically.

🔢 A profile with `mfa_serial` asks for the code in the terminal. That is fine for `metrics get`, but not for a server:
nobody is there to write the next code when the session expires.

### ☸️ EKS

Use [IAM roles for service accounts](https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html)
or [EKS Pod Identity](https://docs.aws.amazon.com/eks/latest/userguide/pod-identities.html). The exporter does not
need any configuration for them: with a service account, `AWS_ROLE_ARN` is its own role and is not assumed twice. There is an example in [Deployment](deployment.md#%EF%B8%8F-kubernetes).

### 🖥️ ECS and EC2

Give the policy to the task role or to the instance profile, and set `AWS_REGION`. Nothing else.

## ✅ Check it

```bash
aws sts get-caller-identity
aws_cloudwatch_exporter metrics get --metricsFiles metrics.yaml --debug
```

With `--debug` the log says which profile or role it uses. It never has the keys.

> [!WARNING]
> 🔑 The versions before 0.1.0 wrote every environment variable to the log with `--debug`, `AWS_SECRET_ACCESS_KEY`
> included. If you used it, change those keys.
