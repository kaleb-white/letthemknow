#!/bin/bash

# Description: Deploys nginx, react spa, go server, keycloak for development or production.

VERBOSE=0

debug() { if [[ $VERBOSE -eq 1 ]]; then echo "[DEBUG]" $1 >&1; fi; }
log() { echo "[INFO] $1" >&1; }
warn() { echo "[WARN] $1" >&1; }
error() { echo "[ERROR] $1" >&1; exit 1; }

# Options
HELP_STRING="""-b / --build: Build <react|api|nginx>, comma-separated.
	-r / --run: Run <react|api|nginx>, comma-separated.
	-h / --help: Print help string
	-v / --verbose: Print operation details to stdout"""

BUILD=0
BUILD_ARGS=
RUN_ARGS=

while [[ $# -gt 0 ]]; do
  case $1 in
		-r|--run)
			RUN_ARGS="$2"
			shift
			shift
			;;
    -b|--build)
      BUILD=1
		  BUILD_ARGS="$2"
      shift 
      shift
      ;;
    -v|--verbose)
      VERBOSE=1
      shift
      ;;
    -h|--help)
			printf "$HELP_STRING"
			exit 0
      ;;
    -*|--*)
     echo "Unknown option $1"
      exit 1
      ;;
    *)
      shift # past argument
      ;;
  esac
done

docker info > /dev/null 2>&1 
if [[ $? -eq 1 ]]; then
	error "Docker daemon is not running. Please start daemon and rerun."
	exit 1
fi

rg -q 'letthemknow$' <<< "$PWD"
if [[ $? -eq 1 ]]; then
	error "Call this script from the repo root, not from $PWD."
	exit 1
fi

log "Sourcing .env..."
set -a && source .env && set +a

BUILD_TARGETS=()
if [[ $BUILD -eq 1 ]]; then
	log "Parsing build args $BUILD_ARGS..."
	BUILD_TARGETS=(${BUILD_ARGS//,/ })
	for BUILD_TARGET in "${BUILD_TARGETS[@]}"; do
		case $BUILD_TARGET in
		  react)
				log "Build react not yet configured."
				;;
			api)
				log "Building api..."
				docker build . -f docker/message-server.Dockerfile --target api -t $BUILD_TARGET &
				;;
			nginx)
				log "Building nginx..."
				docker build -f docker/nginx.Dockerfile . -t $BUILD_TARGET &
				;;
			keycloak)
				log "Building keycloak..."
				docker build -f docker/keycloak.Dockerfile . -t $BUILD_TARGET --build-arg PROXY_URL="${KEYCLOAK_PROXY_URL}" &
				;;
			*)
				warn "Didn't recognize build target $BUILD_TARGET."
				;;
		esac
	done
fi
wait

log "Creating network..."
NETWORK_CREATE_RESULT=$(docker network create "$DOCKER_NETWORK" 2>&1)
log "Network created."

log "Parsing run args $RUN_ARGS..."
: ${RUN_ARGS:=keycloak,react,nginx,api}
RUN_TARGETS=(${RUN_ARGS//,/ })

for RUN_TARGET in "${RUN_TARGETS[@]}"; do
	case $RUN_TARGET in
		react)
			log "Run react not yet configured."
			;;
		api)
			log "Running api..."
			if docker stop $RUN_TARGET > /dev/null 2>&1; then
				log "Stopped $RUN_TARGET, deleting it then restarting..."
				docker rm $RUN_TARGET > /dev/null 2>&1
			else
				log "$RUN_TARGET not found, starting..."
			fi
			
			docker run -d \
				-p "${API_PORT}:${API_PORT}" \
				--network=${DOCKER_NETWORK} \
				--hostname api \
				--name $RUN_TARGET \
				--env-file .env $RUN_TARGET > /dev/null 2>&1
			;;
		nginx)
			log "Running nginx..."
			if docker stop $RUN_TARGET > /dev/null 2>&1; then
				log "Stopped $RUN_TARGET, deleting it then restarting..."
				docker rm $RUN_TARGET > /dev/null 2>&1
			else
				log "$RUN_TARGET not found, starting..."
			fi
			docker run -d \
				-p ${NGINX_PORT}:${NGINX_PORT} \
				--network=${DOCKER_NETWORK} \
				--name $RUN_TARGET \
				--env-file .env $RUN_TARGET > /dev/null
			;;
		keycloak)
			log "Running keycloak..."

			# Start postgres for keycloak persistence
			log "Running postgres first..."
			POSTGRES_TARGET=keycloak-postgres
			if docker stop $POSTGRES_TARGET > /dev/null 2>&1; then
				log "Stopped $POSTGRES_TARGET, deleting it then restarting..."
				docker rm $POSTGRES_TARGET > /dev/null 2>&1
			else
				log "$POSTGRES_TARGET not found, starting..."
			fi
			docker run -d \
				-p ${KEYCLOAK_POSTGRES_PORT}:${KEYCLOAK_POSTGRES_PORT} \
				--network=${DOCKER_NETWORK} \
				--hostname keycloak-postgres \
				--name $POSTGRES_TARGET \
				-e POSTGRES_PASSWORD=$KC_DB_PASSWORD \
				-v $KC_DB_VOLUME_NAME:/var/lib/postgresql \
				postgres:18 > /dev/null

			# Provision keycloak user and db
			log "Creating postgres keycloak superuser..."
			CREATE_USER_RESULT=$(docker exec $POSTGRES_TARGET psql -U postgres -c "CREATE USER $KC_DB_USERNAME WITH PASSWORD '$KC_DB_PASSWORD' SUPERUSER;" 2>&1) 
			if [[ $? -ne 0 ]] && ! rg -q -i "already exists" <<< "$CREATE_USER_RESULT"; then
				error "Failed to create $KC_DB_USERNAME user. Error: $CREATE_USER_RESULT"
			fi
			log "$KC_DB_USERNAME user created."

			CREATE_TABLE_RESULT=$(docker exec $POSTGRES_TARGET psql -U postgres -c "CREATE DATABASE keycloak OWNER $KC_DB_USERNAME;" 2>&1)
			if [[ $? -ne 0 ]] && ! rg -q -i "already exists" <<< "$CREATE_TABLE_RESULT"; then
				error "Failed to create keycloak table. Error: $CREATE_TABLE_RESULT"
			fi
			log "keycloak table created."
			
			# Run keycloak
			log "Now running keycloak..."
			if docker stop $RUN_TARGET > /dev/null 2>&1; then
				log "Stopped $RUN_TARGET, deleting it then restarting..."
				docker rm $RUN_TARGET > /dev/null 2>&1
			else
				log "$RUN_TARGET not found, starting..."
			fi
			docker run -d \
				-p ${KEYCLOAK_PORT}:${KEYCLOAK_PORT} \
				--network=${DOCKER_NETWORK} \
				--hostname ${KEYCLOAK_HOST} \
				--name $RUN_TARGET \
				--env-file .env \
				$RUN_TARGET start-dev \
				--hostname=${KEYCLOAK_HOSTNAME} \
				--proxy-headers xforwarded \
				> /dev/null

			# Poll until healthy
			log "Healthchecking keycloak..."
			KEYCLOAK_READY="false"
			KEYCLOAK_EXITED="false"
			NOW=$(date +%s)
			ITERATIONS=0
			UNIX_TIMEOUT=$(( $NOW + ${KC_STARTUP_TIMEOUT_SECONDS:-30} ))
			while [[ $KEYCLOAK_READY == "false" && $KEYCLOAK_EXITED == "false" ]] && (( $NOW < $UNIX_TIMEOUT )); do
				# Wait until curl denies access or container status is exited
				log "Health checking, check number $ITERATIONS..."

				curl -sS -w "%{http_code}" $URL:$KEYCLOAK_PORT/admin/realms/master 2>&1 | rg -q '401$'
				if [ ! $? ]; then
					KEYCLOAK_READY="true"
					continue
				fi
			
				STATUS=$(docker container inspect $RUN_TARGET | jq '.[0].State.Status')
				if [[ "$STATUS" =~ "exited" ]]; then
					KEYCLOAK_EXITED="true"
					continue
				fi

				sleep 1

				ITERATIONS=$(( $ITERATIONS + 1 ))
				NOW=$(date +%s)
			done

			if [[ $KEYCLOAK_EXITED == "true" ]]; then
				error "Failed to start keycloak"
			fi

			log "Keycloak running, bootstrapping..."
			keycloak/bootstrap_keycloak.sh
			;;
		*)
			warn "Didn't recognize run target $RUN_TARGET."
			;;
	esac
done

