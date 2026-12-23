# Fujimagine

Type an idea for an app on your Atari. A coding agent on your computer builds it, and the Atari
boots the result through a [FujiNet](https://fujinet.online). Switch the Atari off and on, and you
are back in the chat to ask for changes.

Works with Atari 8-bit computers (48K, XL, XE) and with Claude Code or Codex.

**This is an alpha version.** It works on an Atari 800XL with a FujiNet, and much of it is still
unfinished. Please [report](../../issues) what goes wrong, with the lines the server shows.

## What you need

- an Atari 8-bit computer with 48K or more, XL and XE included
- a FujiNet on the same network, best with an SD card in it. **Its firmware must be newer than v1.6.1**,
  the latest release at the time of writing: Fujimagine needs web API version 2, which came into the
  [firmware's](https://github.com/FujiNetWIFI/fujinet-firmware) `master` branch in August 2026. To check, open
  `http://fujinet.local/api/v1/status` in a browser; it must say `"api_version": 2` or more
- a computer with macOS, Linux or Windows
- an account for [Claude Code](https://code.claude.com) or [Codex](https://developers.openai.com/codex).
  Every message to the agent counts towards its limits or costs

Fujimagine helps to install the rest: the agent, the build tools and, if you like,
[AltirraSDL](https://github.com/ilmenit/AltirraSDL), with which the agent can try its builds.

## Start

1. Get the file for your computer from the [releases](../../releases) and unpack it: `macos-arm64` for a Mac
   with Apple silicon, `macos-amd64` for one with Intel, `linux` or `windows` with `amd64` for most PCs.
2. Open a terminal in the unpacked folder and start it:

       ./fujimagine

   It shows a checklist and offers the command for whatever is missing. Nothing is installed or changed
   before you press Enter on it. Once everything is in place, it goes straight to the server. Leave it running.
3. Restart the FujiNet and switch the Atari off and on.

The program is not signed yet, so the system may refuse to start it at first:

- **macOS:** run `xattr -d com.apple.quarantine fujimagine` in the folder once.
- **Windows:** choose "More info", then "Run anyway". Allow it in the firewall for private networks.

The same without a screen, for scripts and services:

    fujimagine doctor     # checks what is there
    fujimagine setup      # once
    fujimagine serve      # leave it running

To update, replace the program and start it. It brings the Atari program on the SD card up to date;
switch the Atari off and on afterwards. `fujimagine restore` gives the FujiNet its own CONFIG back.

### Build tools

Apps are compiled in one of two ways:

- **[defoogi](https://github.com/FozzTexx/defoogi)**, a container with the compilers for all FujiNet
  computers. It needs Docker or Podman (OrbStack, Colima and Rancher Desktop should do as well) and a
  download of 2.6 GB. The container gets no network, no privileges, and only the app's folder.
- **this computer's own** `make`, [cc65](https://cc65.github.io),
  [`dir2atr`](https://www.horus.com/~hias/atari/) and [`atr`](https://github.com/jhallen/atari-tools).
  They are used if all of them are on the PATH, except on Windows.

`--builder` and `--engine` choose for you.

### Which systems are tested

macOS is tested throughout, Podman on Linux only. On Linux, the setup and server screens were run in a
container, not the agents. **On Windows it has only been started, not used.** Claude Code has no sandbox
for shell commands there, so it gets no shell: it edits files and asks the server to build. That way of
working is tested, on macOS. Codex brings its own Windows sandbox.

`setup` puts the frontend on the FujiNet's SD card, makes it the disk the FujiNet boots instead of
CONFIG, and enters this computer in a free host slot. `fujimagine restore` undoes that. Without an SD
card, use `setup --no-sd`; the Atari then only starts while `serve` is running.

`serve` needs TCP port 6580 and port 16384 (TCP and UDP) for its built-in TNFS server. The FujiNet cannot
use another port, so a `tnfsd` on the same computer must be stopped first.

## Options

All commands take these and remember them:

| Option | Meaning |
|---|---|
| `--fujinet ADDRESS` | the FujiNet's web page, if it is not found by itself |
| `--password WORD` | its password, if it has one |
| `--agent claude` or `codex` | which agent builds; the default is the first one installed |
| `--model NAME` | the agent's model |
| `--projects FOLDER` | where the apps go; `~/Fujimagine` by default |
| `--reference FOLDER` | a folder the agent may read for examples; repeat for more, `none` clears the list |
| `--builder native` or `defoogi` | how apps are compiled; `auto` chooses |
| `--engine docker` or `podman` | what runs defoogi; `auto` chooses |
| `--emulator PATH` | the AltirraSDL program |
| `--address ADDRESS` | this computer's address, if the wrong one is detected |

## On the Atari

It starts with a READY prompt: type an idea for an app. ESC opens the menu with your apps and the state of
the connection; the chat of an app shows its latest messages.

The agent first asks a few questions about a new app, then shows a short plan. It builds only after you
have approved that plan.

When you start an app, the Atari shows how to get back. HELP in the app returns to the chat at any time,
on computers that have the key (not the 400 and 800); switching off and on always does. A setup without an
SD card needs about 10 seconds after the app has started; before that, HELP starts the app again. Ask for a
final version if you want one without the HELP key.

| Key | |
|---|---|
| RETURN | send what you typed, or open an app; alone: approve the plan, or let the agent choose |
| START | run the latest build |
| ESC or OPTION | open or leave the menu; the agent keeps working |
| SELECT | stop the agent |
| CTRL + up, down | older and newer messages |

One agent works at a time; messages to other apps wait their turn.

## Your apps

Each app has a folder with its source in `app/` and every build in `builds/`, together with a zip of the
source it was made from.

## Security

The agent runs without asking for permission, so it is confined:

- It can write only to the app's own folder, and its commands have no network.
- Neither can reach Docker (checked on macOS); the server starts the container for them.
- Claude Code can read only that folder, the build tools and your `--reference` folders. **Codex can
  read all your files**: its sandbox only limits writing. Its commands cannot send them anywhere, but
  what it reads goes to the model.
- The programs it makes run only on the Atari and in the emulator.

The two open ports accept only the FujiNet's address.

## Building it

    make                  # bin/fujimagine for this computer
    make test
    make release          # all downloads, in dist/

This needs Go 1.24, Python 3, and cc65, `dir2atr` and `atr` for the Atari program. Without those three, build
that part in the container and leave it out after that:

    make client-in-defoogi
    make CLIENT=

To release a version, push a tag such as `v0.1.0-alpha.1`. GitHub then builds the downloads, starts one on
each system, and makes a draft release to publish by hand.

## Development

- `docs/protocol.md`: how the frontend talks to the server
- `internal/tui/`: the setup and server screens; `test/e2e/fake-fujinet` stands in for a FujiNet there
- `client/`: the frontend, in C for cc65; `template/` and `skills/`: what each new app starts with
- `test/e2e/rig.sh`: a private emulator, FujiNet-PC and server to try it all without hardware

## License

GNU General Public License, version 3; see `LICENSE`. Apps made with Fujimagine contain
[fujinet-lib](https://github.com/FujiNetWIFI/fujinet-lib), which has the same license; that matters if you pass
them on.
