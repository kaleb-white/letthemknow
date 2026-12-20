#!/bin/bash

# Description: Copies the .env-set KC_BOOTSTRAP_ADMIN_PASSWORD into the clipboard on a windows machine.

log() { echo "[INFO] $1" >&1; }
warn() { echo "[WARN] $1" >&1; }
error() { echo "[ERROR] $1" >&1; exit 1; }

HELP_STRING="""Copies the .env-set KC_BOOTSTRAP_ADMIN_PASSWORD into the clipboard on a windows machine.
"""

while [[ $# -gt 0 ]]; do
  case $1 in
    -h|--help)
			printf "HELP_STRING"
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

PWD=$(pwd)

rg -q 'letthemknow$' <<< "$PWD"
if [[ $? -eq 1 ]]; then
	error "Call this script from the repo root, not from $PWD."
fi	

set -a && source .env > /dev/null 2>&1 && set +a
if echo "$KC_BOOTSTRAP_ADMIN_PASSWORD" | clip; then
	log "Copied KC_BOOTSTRAP_ADMIN_PASSWORD to clipboard."
else
	error "Failed to copy KC_BOOTSTRAP_ADMIN_PASSWORD to clipboard."
fi
