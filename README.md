<div align="center">
  <img src=".asset/logo.svg" alt="rexdiff logo" width="160">
  <h1>rexdiff</h1>
  <p>
    <i>Review what your coding agent changed, without leaving <a href="https://www.superlogical.com/rex">Rex</a>.</i><br>
    Think <a href="https://github.com/persiyanov/herdr-reviewr">herdr-reviewr</a>, but for Rex.
  </p>
  <p>
    <a href="https://github.com/rednafi/rexdiff/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/rednafi/rexdiff?style=flat-square&color=e8409a"></a>
    <a href="https://github.com/rednafi/rexdiff/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/rednafi/rexdiff/ci.yml?branch=master&style=flat-square&label=ci"></a>
    <img alt="macOS and Linux" src="https://img.shields.io/badge/macOS%20%7C%20Linux-arm64%20%7C%20amd64-8b4cf7?style=flat-square">
    <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-ff5a3c?style=flat-square"></a>
  </p>
  <br>
  <p>
    <b>
      <a href=".doc/user.md">User guide</a>
      &nbsp;·&nbsp;
      <a href=".doc/arch.md">Architecture</a>
      &nbsp;·&nbsp;
      <a href=".doc/dev.md">Development</a>
      &nbsp;·&nbsp;
      <a href=".doc/test.md">Tests</a>
    </b>
  </p>
</div>

<p align="center">
  <img src=".asset/demo.webp" alt="An agent edits a Go file. rexdiff opens beside it, two comments go to the agent, and the agent fixes both.">
</p>

## Why

- The diff opens in a Rex pane beside the agent, so you don't switch apps.
- The last-turn scope shows only what changed since the agent's most recent turn started.
- Press `s` and rexdiff pastes your comments into the agent's input, each with its file
  and line.

## Install

```sh
# macOS
brew tap rednafi/rexdiff https://github.com/rednafi/rexdiff
brew trust rednafi/rexdiff
brew install --cask rexdiff
rexdiff install

# Linux
v=$(curl -fsSL https://api.github.com/repos/rednafi/rexdiff/releases/latest | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p')
mkdir -p ~/.local/bin && curl -fsSL "https://github.com/rednafi/rexdiff/releases/download/$v/rexdiff-$v-linux-$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz" | tar -xz -C ~/.local/bin rexdiff && rexdiff install
```

Then press <kbd>Shift</kbd>+<kbd>Cmd</kbd>+<kbd>R</kbd> next to an agent.
