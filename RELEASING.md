# Releasing

Pushing a version tag tests CLICode on macOS, Linux and Windows, and then publishes it to GitHub Releases, Homebrew, winget and apt:

```bash
git tag v0.1.0
git push origin v0.1.0
```

A tag with a dash, such as `v0.1.0-rc1`, is a test version. It goes to GitHub Releases only.

Never move or reuse a tag that has been published. Homebrew and winget check that a version's files have not changed. If a release is broken, publish the next number.

Stay on `v0` and `v1` numbers. From `v2.0.0`, Go needs the module path in `go.mod` to end in `/v2`.

## Setting up, once

A publisher that is not set up is skipped, so these can be done one at a time.

### Homebrew and winget

1. Create an empty public repository called `homebrew-tap`, with a README so that it has a `main` branch.
2. Fork [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs), keeping its name.
3. Create a [classic access token](https://github.com/settings/tokens/new) with only the `public_repo` scope. It can write to all your public repositories, so give it an expiry date and put it nowhere but the next step.
4. In the CLICode repository, go to Settings › Secrets and variables › Actions, and add it as `PUBLISH_TOKEN`.

Each release opens a pull request at Microsoft. The first one takes longest, and may ask you to accept their contributor agreement.

### apt

1. Create a signing key. Users' machines trust it from then on, so keep a backup somewhere safe.

   ```bash
   gpg --batch --passphrase '' --quick-generate-key 'CLICode packages' ed25519 sign never
   gpg --armor --export-secret-keys 'CLICode packages'
   ```

2. Add everything the second command prints as a secret called `APT_SIGNING_KEY`.
3. After the first release, go to Settings › Pages and choose "Deploy from a branch", then `gh-pages`.

## Installing

For the README, once the first release is out:

**macOS and Linux**, with Homebrew

```bash
brew install --cask aashish1502/tap/clicode
```

**Windows**

```powershell
winget install aashish1502.CLICode
```

**Debian and Ubuntu**

```bash
sudo mkdir -p /etc/apt/keyrings
sudo curl -fsSL https://aashish1502.github.io/CLICode/clicode.gpg -o /etc/apt/keyrings/clicode.gpg
echo "deb [signed-by=/etc/apt/keyrings/clicode.gpg] https://aashish1502.github.io/CLICode stable main" | sudo tee /etc/apt/sources.list.d/clicode.list
sudo apt update && sudo apt install clicode
```
