#!/usr/bin/env bash
# Installs clicode with apt from a repository made by apt-repo.sh, the way a user
# would. It changes the system it runs on, so it is for CI.
#
#   scripts/apt-test.sh <repository folder>
set -euo pipefail

# apt reads files as its own user, which cannot see into a home folder.
repo=$(mktemp -d)
cp -R "$1/." "$repo"
chmod -R a+rX "$repo"

sudo install -Dm644 "$repo/clicode.gpg" /etc/apt/keyrings/clicode.gpg
echo "deb [signed-by=/etc/apt/keyrings/clicode.gpg] file:$repo stable main" |
  sudo tee /etc/apt/sources.list.d/clicode.list
sudo apt-get update
sudo apt-get install -y clicode
/usr/bin/clicode --version
