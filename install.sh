#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="${HOME}/.anyskill/bin"
BIN_PATH="${BIN_DIR}/anyskill"

if ! command -v go >/dev/null 2>&1; then
  echo "Go is required to build AnySkill but was not found on PATH." >&2
  echo "Install Go, then rerun ./install.sh." >&2
  exit 1
fi

mkdir -p "${BIN_DIR}"

echo "Building anyskill..."
GO111MODULE=on go build -o "${BIN_PATH}" "${ROOT_DIR}/cmd/anyskill"
chmod +x "${BIN_PATH}"

PATH_LINE='export PATH="$HOME/.anyskill/bin:$PATH"'
case "${SHELL:-}" in
  */zsh)
    PROFILE="${HOME}/.zshrc"
    ;;
  */bash)
    PROFILE="${HOME}/.bashrc"
    ;;
  *)
    PROFILE="${HOME}/.profile"
    ;;
esac

if [[ ":${PATH}:" != *":${BIN_DIR}:"* ]]; then
  if [[ -f "${PROFILE}" ]] && grep -Fq "${PATH_LINE}" "${PROFILE}"; then
    :
  else
    {
      echo ""
      echo "# >>> anyskill >>>"
      echo "${PATH_LINE}"
      echo "# <<< anyskill <<<"
    } >> "${PROFILE}"
  fi
  echo "Installed ${BIN_PATH}"
  echo "Reload your shell or run:"
  echo "  source ${PROFILE}"
else
  echo "Installed ${BIN_PATH}"
fi

echo ""
echo "Next:"
echo "  git clone <company-skills-repo> ~/company-skills"
echo "  anyskill config set repo ~/company-skills"
echo "  anyskill list"
