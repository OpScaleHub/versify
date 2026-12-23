#!/bin/sh
# Entrypoint for the Versify Docker GitHub Action.
# GitHub passes action.yml inputs as INPUT_* environment variables; normalize
# both hyphen and underscore spellings so the action works across runner versions.
set -eu

get_input() {
  normalized=$(printf 'INPUT_%s' "$1" | tr '[:lower:]' '[:upper:]' | tr '-' '_')
  printenv "$normalized" 2>/dev/null || printenv "INPUT_$1" 2>/dev/null || true
}

echo "INFO: Starting Versify Action..."

set --
prefix=$(get_input prefix)
[ -z "$prefix" ] || set -- "$@" "--prefix=$prefix"
baseline=$(get_input baseline)
[ -z "$baseline" ] || set -- "$@" "--baseline=$baseline"
if [ "$(get_input add-suffix)" = "true" ]; then
  set -- "$@" --add-suffix
fi
suffix_format=$(get_input suffix-format)
[ -z "$suffix_format" ] || set -- "$@" "--suffix-format=$suffix_format"
prerelease=$(get_input prerelease)
[ -z "$prerelease" ] || set -- "$@" "--prerelease=$prerelease"
build_metadata=$(get_input build-metadata)
[ -z "$build_metadata" ] || set -- "$@" "--build-metadata=$build_metadata"
initial_version=$(get_input initial-version)
[ -z "$initial_version" ] || set -- "$@" "--initial-version=$initial_version"
path=$(get_input path)
[ -z "$path" ] || set -- "$@" "--path=$path"
config=$(get_input config)
[ -z "$config" ] || set -- "$@" "--config=$config"
if [ "$(get_input no-config)" = "true" ]; then
  set -- "$@" --no-config
fi
working_directory=$(get_input working-directory)
[ -z "$working_directory" ] || set -- "$@" "--dir=$working_directory"
if [ "$(get_input verbose)" = "true" ]; then
  set -- "$@" --verbose
fi

# Versify computes all outputs itself from a single version resolution path.
set -- "$@" --github-output
echo "INFO: Running /versify $*"
exec /versify "$@"
