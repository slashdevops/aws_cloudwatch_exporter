ARG ARCH="amd64"
ARG OS="linux"

# Runs in the architecture of the machine that builds. The final image has no RUN,
# so building it for another architecture does not need emulation.
FROM --platform=${BUILDPLATFORM} quay.io/prometheus/busybox:latest AS home
RUN mkdir -p /tmp/home/nobody/.aws

FROM quay.io/prometheus/busybox-${OS}-${ARCH}:latest

LABEL maintainer="Christian González Di Antonio <christian@slashdevops.com>" \
      org.opencontainers.image.authors="Christian González Di Antonio <christian@slashdevops.com>" \
      org.opencontainers.image.url="https://github.com/slashdevops/aws_cloudwatch_exporter" \
      org.opencontainers.image.documentation="https://github.com/slashdevops/aws_cloudwatch_exporter" \
      org.opencontainers.image.source="https://github.com/slashdevops/aws_cloudwatch_exporter" \
      org.opencontainers.image.licenses="Apache License Version 2.0" \
      org.opencontainers.image.title="AWS CloudWatch exporter for prometheus.io" \
      org.opencontainers.image.description="AWS CloudWatch exporter for prometheus.io"

ARG ARCH="amd64"
ARG OS="linux"
COPY --chmod=755 dist/aws_cloudwatch_exporter-${OS}-${ARCH} /bin/aws_cloudwatch_exporter

ARG PORT="9690"
EXPOSE  ${PORT}
# HEALTHCHECK is evaluated at run time, where a build argument no longer exists
ENV PORT="${PORT}"

# 65534 is nobody
COPY --from=home --chown=65534:65534 /tmp/home/ /home/
ENV HOME="/home/nobody"
USER nobody

HEALTHCHECK CMD wget --spider -S "http://localhost:${PORT}/health" -T 60 2>&1 || exit 1

VOLUME ["/home/nobody"]

ENTRYPOINT  [ "/bin/aws_cloudwatch_exporter" ]
# CMD  [ "/bin/aws_cloudwatch_exporter" ]