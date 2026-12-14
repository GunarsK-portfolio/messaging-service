#!/bin/bash
# Initialize LocalStack SQS for local development.

set -euo pipefail

echo "Initializing SQS..."

# create_pair <queue> <visibility-seconds> <max-receive-count>; the receive count only backstops unsettled messages.
create_pair() {
  local queue="$1" visibility="$2" max_receive="$3"
  local dlq_url dlq_arn

  dlq_url=$(awslocal sqs create-queue --queue-name "${queue}_dlq" \
    --attributes "MessageRetentionPeriod=1209600" --query 'QueueUrl' --output text)

  dlq_arn=$(awslocal sqs get-queue-attributes --queue-url "$dlq_url" \
    --attribute-names QueueArn --query 'Attributes.QueueArn' --output text)

  awslocal sqs create-queue --queue-name "$queue" --attributes "$(cat <<EOF
{
  "VisibilityTimeout": "${visibility}",
  "MessageRetentionPeriod": "345600",
  "RedrivePolicy": "{\"deadLetterTargetArn\":\"${dlq_arn}\",\"maxReceiveCount\":\"${max_receive}\"}"
}
EOF
)" >/dev/null

  echo "  ${queue} (visibility ${visibility}s, maxReceiveCount ${max_receive}) + ${queue}_dlq"
}

# Visibility is at least twice EMAIL_SEND_TIMEOUT (30s).
create_pair emails 90 9

echo "SQS initialization complete"
