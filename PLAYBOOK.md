# cr-cli

# What it Does

# Table of Contents
* Link to [Service Architecture](#service-architecture)
* Link to [Known Alerts](#known-alerts)
* Link to [Owners](#owners)
* Link to [Investigating Unknown Alerts](#investigating-unknown-alerts)
* Link to [Resolving Unknown Alerts](#resolving-unknown-alerts)

# Service Architecture

```mermaid
flowchart TD
    subgraph cr-cli

        sqs[SQS Queue] --> |messages| event_source
        event_source[Lambda Event Source] --> |invocations| lambda
        subgraph roo-service
            lambda[Lambda] --> |Lambda errors| dlq
            dlq[Dead Letter Queue]
        end
        sqs --> |delivery errors| dlq
    end
```

# Known Alerts

* [Alert 1](#alert-1)

## [Alert 1]($datadog-monitor-link)

### User Impact
```
Consumers:
-
Restaurants:
-
Rider:
-
Customer Services:
-
```

### Severity Level

### Service Restoration

# Owners

* [#oncall-team Slack]($slack-link)
* [Team Oncall Pagerduty]($pager-duty-link)

# Investigating Unknown Alertswn Alerts