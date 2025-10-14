# This file is generated via `roo generate config --with-containers`, any changes made outside of
# https://github.com/deliveroo/roo-cli/blob/master/pkg/tools/generate/config/docker/templates/template_Dockerfile_go
# will be overridden in case configuration is regenerated.
# Documentation: https://deliveroo.atlassian.net/wiki/spaces/EN/pages/4129456489/roo-cli+roo+generate+config

FROM alpine:3.20

# Prepend the cluster name when accessing a running container.
RUN echo 'export PS1="[$HOPPER_ECS_CLUSTER_NAME] $PS1"' \
    >> /etc/profile.d/hopper_prompt.sh

# Install dependencies
RUN apk update && \
    apk --update add ca-certificates tzdata && \
    update-ca-certificates && \
    apk add curl && \
    rm -rf /var/cache/apk/*

WORKDIR /usr/bin/

COPY --from=deliveroo/hopper-runner:1.13 /hopper-runner ./hopper-runner

# Copy app binaries.
COPY bin/* .

RUN adduser -D roo
USER roo

# Set hopper-runner as our entrypoint to decrypt all available variables in the
# environment.
ENTRYPOINT ["hopper-runner", "--allow-service-overrides"]
