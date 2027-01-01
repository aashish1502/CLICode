#!/usr/bin/env bash
# Turns .deb files into a signed apt repository, as plain files for any web host.
#
#   scripts/apt-repo.sh <folder with .deb files> <output folder>
#
# Signs with the first secret key gpg has. Needs apt-utils and gnupg.
set -euo pipefail

debs=$1 out=$2
mkdir -p "$out/pool"
cp "$debs"/*.deb "$out/pool/"
cd "$out"

for arch in amd64 arm64; do
  dir=dists/stable/main/binary-$arch
  mkdir -p "$dir"
  apt-ftparchive --arch "$arch" packages pool > "$dir/Packages"
  test -s "$dir/Packages" || { echo "no $arch package found in $debs" >&2; exit 1; }
  gzip -9nk "$dir/Packages"
done

# Written elsewhere first, so that it does not list itself.
release=$(mktemp)
apt-ftparchive \
  -o APT::FTPArchive::Release::Origin=CLICode \
  -o APT::FTPArchive::Release::Label=CLICode \
  -o APT::FTPArchive::Release::Suite=stable \
  -o APT::FTPArchive::Release::Codename=stable \
  -o APT::FTPArchive::Release::Components=main \
  -o APT::FTPArchive::Release::Architectures="amd64 arm64" \
  release dists/stable > "$release"
mv "$release" dists/stable/Release
chmod 644 dists/stable/Release

gpg --batch --yes --clearsign -o dists/stable/InRelease dists/stable/Release
gpg --batch --yes --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release
gpg --batch --yes --export -o clicode.gpg

touch .nojekyll # GitHub Pages would otherwise process the files
