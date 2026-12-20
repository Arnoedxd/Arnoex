# Shared version resolution for build.sh, install.sh and update.sh (source from repository root).
if [ -z "${ARNOEX_BUILD_VERSION:-}" ]; then
  if command -v git >/dev/null 2>&1 && git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    ARNOEX_BUILD_VERSION="$(git describe --tags --always --dirty)"
  else
    ARNOEX_BUILD_VERSION=dev
  fi
fi
ARNOEX_BUILD_VERSION="${ARNOEX_BUILD_VERSION#v}"
export ARNOEX_BUILD_VERSION
