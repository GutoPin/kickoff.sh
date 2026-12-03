<h1 align="center">kickoff.sh</h1>

<p align="center">Five a side football in your terminal.</p>

<p align="center">
  <a href="https://github.com/GutoPin/kickoff.sh/actions/workflows/ci.yml"><img src="https://github.com/GutoPin/kickoff.sh/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/GutoPin/kickoff.sh" alt="MIT license"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/GutoPin/kickoff.sh" alt="Go version">
</p>

<p align="center">
  <img src="assets/demo.gif" alt="two cpu teams playing, a goal and its slow motion replay" width="820">
</p>

`kickoff` is an arcade football game that runs in a terminal: five against five with keepers, a walled pitch so the ball never goes out, a three minute match and a slow motion replay of every goal. You play one team, the CPU plays the other and your team mates. You can also play friends over ssh, or write a bot and enter it in a league.

The pitch is drawn with half blocks (`▀`), two pixels per character cell, and scales to the size of the window.

## Install

### With Go

Go 1.26 or newer, on any system:

```sh
go install github.com/GutoPin/kickoff.sh/cmd/kickoff@latest
```

It lands in `~/go/bin`. If your shell can't find `kickoff`, add that folder to your `PATH`.

### macOS and Linux

Without Go, this downloads the latest build for your machine into the current folder:

```sh
curl -fsSL "https://github.com/GutoPin/kickoff.sh/releases/latest/download/kickoff_$(uname -s | tr A-Z a-z)_$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz" | tar xz kickoff
./kickoff
```

To start it with `kickoff` from any folder:

```sh
sudo mkdir -p /usr/local/bin && sudo mv kickoff /usr/local/bin/
```

The builds are not signed. If you download one with a browser, macOS may refuse to open it: go to System Settings, Privacy & Security, and choose "Open Anyway".

### Windows

1. Download [kickoff_windows_amd64.zip](https://github.com/GutoPin/kickoff.sh/releases/latest/download/kickoff_windows_amd64.zip).
2. Right click it, "Extract All", and double click `kickoff.exe`.
3. If a blue window says Windows protected your PC, choose "More info" and then "Run anyway". It shows up because the file is not signed.

Windows 11 with Smart App Control on refuses it outright. There, install the Linux build inside [WSL](https://learn.microsoft.com/windows/wsl/install) with the commands above, move it to `/usr/local/bin`, and start it from PowerShell or cmd:

```sh
wsl kickoff
```

The [releases page](https://github.com/GutoPin/kickoff.sh/releases/latest) has all the builds, ARM ones included.

### Terminal

At least 40 columns by 18 rows. It looks best in 24-bit colour; where the terminal doesn't have it, the game uses 256 colours.

## Update

```sh
kickoff version   # which one you have
kickoff update    # install the latest release
```

`update` runs `go install` for you, so it needs Go and git. If you downloaded a build, install it again the same way.

## Play

```sh
kickoff
```

| Key | Action |
| --- | --- |
| `w` `a` `s` `d` or arrows | Move |
| `j` | Pass to the team mate you are facing |
| `k` | Shoot |
| `l` | Slide tackle |
| `space` | Sprint for a second |
| `p` | Pause |
| `esc` | Back to the menu |

"How to play" in the menu shows what each key does, one animated scene at a time. Press the key and you take the player over to try it. `kickoff controls` prints the list.

You always control the player with the ball, or the one nearest to it when the other team has it. Your keeper looks after himself until he is holding the ball. He has a yellow marker over his head and an arrow showing which way he faces. While you have the ball, a yellow bar is over the team mate a pass would go to.

Both teams line up in formation for each kickoff. If it is yours, the rival waits for you to press a key, for three seconds at most.

The menu sets the level (easy, normal, hard), both shirts, the pitch, the length of the match, the language (English, Spanish or Portuguese) and whether goals ring the terminal bell. It remembers what you picked, in `kickoff/config.json` under your config directory.

```sh
kickoff --level hard --lang es   # start the menu with these picked, and remember them
kickoff --demo                   # cpu against cpu, until you leave
kickoff --seed 3                 # the same kickoff and the same cpu mistakes every time
kickoff help                     # every command and flag
```

## Replays

A match is its seed plus what every player did on every tick, so a whole match saves to a small file and plays back exactly.

```sh
kickoff --record derby.kickoff   # written when the match reaches full time
kickoff replay derby.kickoff
```

## Play a friend over ssh

One machine runs the server and everybody else plays through plain `ssh`, with nothing to install.

```sh
kickoff serve --addr :2222      # on the server
ssh -p 2222 yourname@the-server  # everyone else
```

Open a room, 1 v 1 or 2 v 2, and pass its four letter code to your friends. Whoever joins after the shirts are taken watches. Shirts nobody takes are played by the CPU, and a player who drops out hands his shirt back to it. Before kickoff anyone in the room can change the two shirts, the pitch, the length and the language with the number keys, and `m` mutes the bell for yourself.

The match runs on the server and players only send keys, so there is no client to tamper with. There are no accounts: anyone who can reach the port can play, and the name shown is whatever user name they typed in the `ssh` command. A server takes up to 256 connections and 64 rooms. Without `--addr` the server only listens on localhost. The host key is created on the first run, in your config directory unless `--key` says otherwise.

## Write a bot

A bot is a WebAssembly module that plays a whole team: sixty times a second it reads the state of the match and answers with what its five players do. [`examples/bots`](examples/bots) has the format and a small bot in Go to start from. Build that one from a clone of the repo and put it in a league with the CPU:

```sh
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o chaser.wasm ./examples/bots/chaser
kickoff league --save replays chaser.wasm cpu:easy cpu:normal cpu:hard
```

```
           team  P  W  D  L  GF  GA  Pts
  1    cpu:hard  6  6  0  0  33   2   18
  2  cpu:normal  6  3  1  2  12   6   10
  3    cpu:easy  6  1  1  4   3   9    4
  4      chaser  6  1  0  5   4  35    3
```

Every team plays every other at home and away, and `--save` keeps a replay of each match. The example bot loses all but one of them, so there is room to improve on it. The league runs on your machine; there is no hosted one.

## Tuning the CPU with numbers

`kickoff sim` plays matches with no screen and prints what happened. I balanced the three levels with it: change a number in `internal/ai`, run a thousand matches, read the table. The first version of the CPU averaged 22 goals a match.

```sh
kickoff sim --matches 1000 --home hard --away normal
```

```
1000 matches of 3 min, hard v normal, seeds 1-1000 (4.5s)

home wins 588   draws 230   away wins 182

per match        home     away
goals            1.95     1.00
shots            21.8      9.8
passes           33.2     44.2
tackles          26.5     10.8
saves             7.8     17.0
possession        51%      49%
```

The same run for the other pairings, 1000 matches each:

| Home v away | Home wins | Draws | Away wins | Goals per match |
| --- | --- | --- | --- | --- |
| normal v normal | 371 | 272 | 357 | 1.45 - 1.45 |
| hard v normal | 588 | 230 | 182 | 1.95 - 1.00 |
| normal v easy | 887 | 93 | 20 | 2.76 - 0.26 |
| hard v easy | 965 | 34 | 1 | 3.65 - 0.11 |

A thousand three minute matches take about five seconds on a laptop (i9-12900H): one tick of the match, both teams thinking included, costs around 430 ns and allocates nothing. Drawing a 120x40 pitch takes about 0.16 ms. To measure it yourself:

```sh
go test ./internal/ai ./internal/render -run xxx -bench . -benchmem
```

## How it works

- `internal/sim` is the match: players, ball, goals and rules on a fixed 60 Hz step. It never reads the clock or the terminal and owns its random numbers, so the same seed and the same actions always give the same match. Replays, the headless mode and the tests depend on that.
- `internal/ai` plays a team. Every player has a formation spot that slides with the ball; the one nearest the ball leaves it to press or to attack. Levels differ in how often a player thinks, how well he aims and how readily he tackles; on easy he also runs slower and never sprints.
- `internal/input` deals with the keyboard. Most terminals report a key going down but never coming up, so a press keeps you running for a moment and the key repeats that follow renew it. When the terminal supports the kitty keyboard protocol the game uses real key releases instead.
- `internal/render` turns the world into half block cells, `internal/ui` holds the screens, `internal/replay` the saved matches and `internal/narrate` the commentary.
- `internal/server` is the ssh server, built on [Wish](https://github.com/charmbracelet/wish). Each room steps its own match in a goroutine and every session draws that same match.
- `internal/bot` runs WebAssembly teams with [wazero](https://wazero.io), and `internal/league` plays them against each other.

## Notes

- Without key release events a single tap moves the player for about half a second, because the game has to wait out the keyboard's repeat delay before it can tell a tap from a hold. Diagonals are unreliable in that mode too: terminals only repeat the last key pressed. The bottom right corner of the match says `keys: release` or `keys: repeat` so you know which one you got.
- So far the game itself has only been run on Linux, under WSL. On macOS and Windows the tests run on every push, but the game has not been tried there.
- It is arcade football. There are no fouls, offsides, throw-ins or corners; the ball bounces off the walls.
- A shot heading roughly for the goal is pulled inside the posts, since eight directions are not enough to aim with. The keeper still saves most of them.
- Sprint is a one second burst with a three second rest, not a held key, for the same keyboard reason.
- Replay files are tied to the version that wrote them. They should play the same on another machine, since the sim avoids fused multiply-add, but that has only been checked on amd64.
- A recording is only written at full time. Leaving early saves nothing.
- The only sound is the terminal bell, on goals and the final whistle. What it sounds like, or whether it sounds at all, is up to your terminal.
- Only a match on your own machine can be paused.
- Team names and the ssh lobby are not translated.
- Over ssh the match is drawn on the server and sent as text, so it is only as smooth as the connection. It has been tried on localhost, not across the internet.
- A bot's time limit is real time, so a league on a very slow or busy machine can stop a bot that would have been fine elsewhere.
- In the stats, a shot is a hard kick aimed at the other goal and a save is a shot the keeper caught or pushed away. Clearances count as neither.

## Development

```sh
go test ./...
go run ./cmd/kickoff
```

## License

MIT
