#!/usr/bin/env bash
set -euo pipefail
source "$(dirname -- "$0")/common.sh"
require_root
acquire_lock
trap release_lock EXIT
cleanup_owned
printf 'Owned MedoDPI resources removed. Capture files preserved.\n'
