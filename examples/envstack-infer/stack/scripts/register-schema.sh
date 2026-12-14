#!/bin/sh
# Makes topic campaign-events and registers a JSON schema for it, the way a
# service that publishes with a schema would. Run with envstack exec, which
# sets PROOFSTACK_VAR_bus_admin.
set -eu
topic="$PROOFSTACK_VAR_bus_admin/admin/v2/persistent/public/default/campaign-events"
curl -fsS -X PUT "$topic" >/dev/null || true
curl -fsS -o /dev/null -X POST "$PROOFSTACK_VAR_bus_admin/admin/v2/schemas/public/default/campaign-events/schema" \
  -H 'Content-Type: application/json' \
  -d '{"type":"JSON","properties":{},"schema":"{\"type\":\"record\",\"name\":\"CampaignEvent\",\"fields\":[{\"name\":\"type\",\"type\":\"string\"},{\"name\":\"campaign_id\",\"type\":\"string\"},{\"name\":\"budget_cents\",\"type\":\"long\"},{\"name\":\"note\",\"type\":[\"null\",\"string\"]}]}"}'
echo "registered the campaign-events schema"
