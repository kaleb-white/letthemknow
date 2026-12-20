#!/bin/bash

# Description: uses the running keycloak instance to create necessary authentication and authorization resources idempotently
# Steps:
# - Get admin bearer token
# - Create realm
# - Create client scope for groups
# - Create oidc client
# - Set valid redirect URIs and web origins
# - 
#

: ${VERBOSE:=1}

log_always() { echo "[INFO] $1" >&1; }
log() { if [[ $VERBOSE -eq 1 ]]; then echo "[INFO] $1" >&1; fi; }
warn() { if [[ $VERBOSE -eq 1 ]]; then echo "[WARN] $1" >&1; fi; }
error() { echo "[ERROR] $1" >&2; exit 1; }


# Globals
KEYCLOAK_DIR=$(pwd)/keycloak
ENV_FILE=$(pwd)/.env

# Source .env
set -a && source "$ENV_FILE" 2>&1 >/dev/null && set +a

# Env dependent globals
KEYCLOAK_HOST=localhost
BASE_URL=http://${KEYCLOAK_HOST}:${KEYCLOAK_PORT}

# Parse curl response for response code, continue on 409 / 200 / 201 / 204, error on other.
# $1: raw
# $2: copy on failure
parse_response() {
	local response_code=$(rg -o '[1-9][0-9]{2}$' <<< "$1")
	local json=$(rg '[1-9][0-9]{2}$' -r '' <<< "$1")

	if [[ $? -ne 0 ]]; then
		error "Couldn't find response code on response ""$1"
	elif [[ "$response_code" != "409" && "$response_code" != "200" && "$response_code" != "201" && "$response_code" != "204" ]]; then
		error "$2"" Raw response: ""$json" 
	fi
	echo "$json"
}

use_windows_drive_prefix() {
	sed "s/^\/c/C:/" <<< "$1" 
}

# Check container with keycloak image is running	
KEYCLOAK_IMAGE_MUST_INCLUDE=keycloak
docker ps --format json | jq '.Image' | rg -q "$KEYCLOAK_IMAGE_MUST_INCLUDE"

if [[ $? -ne 0 ]]; then
	error "No container running with a keycloak image. Please start keycloak and rerun."
fi

# Get admin-cli bearer token
RAW=$(curl -sS -X POST "${BASE_URL}"/realms/master/protocol/openid-connect/token \
  --header 'Content-Type: application/x-www-form-urlencoded' \
  --data "client_id=admin-cli" \
  --data "grant_type=password" \
  --data username="${KC_BOOTSTRAP_ADMIN_USERNAME}" \
	--data password="${KC_BOOTSTRAP_ADMIN_PASSWORD}")

if [[ $? -ne 0 ]]; then
	error "Failed to fetch admin-cli client bearer token via direct authorization grant. Raw curl response: ${RAW}"
fi

ADMIN_CLI_TOKEN=$(jq -r '.access_token' <<< "${RAW}")

# Create realm
log "Creating realm..."
CREATE_REALM_URL="${BASE_URL}"/admin/realms
RAW=$(curl -sS -w '%{http_code}' -X POST "$CREATE_REALM_URL" \
	-H "Authorization: bearer ""${ADMIN_CLI_TOKEN}" \
	-H "Accept: application/json" \
	-H "Content-Type: application/json" \
	-d "{\"realm\": \""${KC_REALM}"\", \"enabled\": true}")

parse_response "$RAW" "Failed to create realm." 1> /dev/null
log "Realm verified."

# Update realm
log "Updating realm..."
UPDATE_REALM_URL="${BASE_URL}"/admin/realms/"${KC_REALM}"
RAW=$(curl -sS -w '%{http_code}' -X PUT "$UPDATE_REALM_URL" \
	-H "Authorization: bearer ""${ADMIN_CLI_TOKEN}" \
	-H "Accept: application/json" \
	-H "Content-Type: application/json" \
	-d @$(use_windows_drive_prefix "$KEYCLOAK_DIR"/realm.json))

parse_response "$RAW" "Failed to update realm." 1> /dev/null
log "Realm verified."


# Create group client scope
log "Creating groups client scope..."
CREATE_CLIENT_SCOPE_URL="${BASE_URL}"/admin/realms/"${KC_REALM}"/client-scopes
RAW=$(curl -sS -w '%{http_code}' -X POST "$CREATE_CLIENT_SCOPE_URL" \
	-H "Authorization: bearer ""${ADMIN_CLI_TOKEN}" \
	-H "Accept: application/json" \
	-H "Content-Type: application/json" \
	-d @$(use_windows_drive_prefix "$KEYCLOAK_DIR"/groups_client_scope.json))

parse_response "$RAW" "Failed to create groups client scope." 1> /dev/null
log "Groups client scope created."


# Create client
log "Creating client..."
client_json=$(envsubst < "$KEYCLOAK_DIR""/client.json")
CREATE_CLIENT_URL="${BASE_URL}"/admin/realms/"${KC_REALM}"/clients
RAW=$(curl -sS -w '%{http_code}' -X POST "$CREATE_CLIENT_URL" \
	-H "Authorization: bearer ""${ADMIN_CLI_TOKEN}" \
	-H "Accept: application/json" \
	-H "Content-Type: application/json" \
	-d "${client_json}"
)

parse_response "$RAW" "Failed to create client." 1> /dev/null
log "Client verified."

# Write client id to env
log "Retrieving client secret..."
GET_CLIENT_URL="${BASE_URL}"/admin/realms/"${KC_REALM}"/clients
RAW=$(curl -sS -w '%{http_code}' -X GET "$GET_CLIENT_URL" \
	-H "Authorization: bearer ""${ADMIN_CLI_TOKEN}" \
	-H "Accept: application/json")

JSON=$(parse_response "$RAW" "Failed to retrieve client." | jq ".[] | select(.clientId | contains(\"""$KC_CLIENT_POOL_ID""\"))")
CLIENT_SECRET=$(jq -r '.secret' <<< "$JSON")

sed -i "s/KC_CLIENT_POOL_SECRET=.*$/KC_CLIENT_POOL_SECRET=""${CLIENT_SECRET}""/" "$ENV_FILE"

if [[ $? -ne 0 ]]; then 
	error "Failed to write client secret to env"
fi
log "Wrote client secret."

# PUT Client config
log "PUT'ing latest client config..."
CLIENT_ID=$(jq -r '.id' <<< "$JSON")
UPDATE_CLIENT_URL="${BASE_URL}"/admin/realms/"${KC_REALM}"/clients/"${CLIENT_ID}"
RAW=$(curl -sS -w '%{http_code}' -X PUT "$UPDATE_CLIENT_URL" \
	-H "Authorization: bearer ""${ADMIN_CLI_TOKEN}" \
	-H "Accept: application/json" \
	-H "Content-Type: application/json" \
	-d "${client_json}")

parse_response "$RAW" "Failed to update client." 1> /dev/null
log "Updated client config."

# Create roles
log "Creating roles..."
CREATE_ROLE_URL="${BASE_URL}"/admin/realms/"${KC_REALM}"/roles
IFS=, read -a roles <<< "$KC_REALM_ROLES"
for role in "${roles[@]}"; do
	log "Creating role $role..."
	RAW=$(curl -sS -w '%{http_code}' -X POST "$CREATE_ROLE_URL" \
	-H "Authorization: bearer ""${ADMIN_CLI_TOKEN}" \
	-H "Accept: application/json" \
	-H "Content-Type: application/json" \
	-d "{\"name\": \"$role\", \"description\": \"\", \"attributes\": {}}")

	parse_response "$RAW" "Failed to create role." 1> /dev/null
	log "Created role $role."
done

# Create groups
log "Creating groups..."
CREATE_GROUP_URL="${BASE_URL}"/admin/realms/"${KC_REALM}"/groups
IFS=, read -a groups <<< "$KC_REALM_GROUPS"
for group in "${groups[@]}"; do
	log "Creating group $role..."
	RAW=$(curl -sS -w '%{http_code}' -X POST "$CREATE_GROUP_URL" \
	-H "Authorization: bearer ""${ADMIN_CLI_TOKEN}" \
	-H "Accept: application/json" \
	-H "Content-Type: application/json" \
	-d "{\"name\": \"$group\", \"description\": \"\", \"attributes\": {}}")

	parse_response "$RAW" "Failed to create group." 1> /dev/null
	log "Created group $role."
done

