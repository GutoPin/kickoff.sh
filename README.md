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

```sh
go install github.com/GutoPin/kickoff.sh/cmd/kickoff@latest
```

Requires Go 1.26 or newer. Without Go, the [releases page](https://github.com/GutoPin/kickoff.sh/releases) has binaries for Linux, macOS and Windows: unpack one and put `kickoff` on your `PATH`.

Either way it needs a terminal with 24-bit colour. So far it has only been run on Linux, under WSL; the macOS and Windows binaries are built but untested.

```sh
kickoff --version   # version and the commit it was built from
kickoff update      # install the latest main branch
```

`update` runs `go install` for you, so it needs Go and git on your `PATH`.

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

You always control the player with the ball, or the one nearest to it when the other team has it. Your keeper looks after himself until he is holding the ball. The yellow dot is over the player you control; while you have the ball, a yellow bar is over the team mate a pass would go to.

The menu sets the level (easy, normal, hard), both shirts, the pitch, the length of the match, the language (English, Spanish or Portuguese) and whether goals ring the terminal bell. It remembers what you picked, in `kickoff/config.json` under your config directory.

```sh
kickoff --level hard --lang es   # start the menu with these picked, and remember them
kickoff --demo                   # cpu against cpu, until you leave
kickoff --seed 3                 # the same kickoff and the same cpu mistakes every time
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

A bot is a WebAssembly module that plays a whole team. Sixty times a second it is handed the state of the match and answers with what its five players do. Any language that compiles to WebAssembly works.

The module exports two functions:

| Export | What it does |
| --- | --- |
| `buffer() i32` | Returns the address of at least 256 bytes of its own memory |
| `tick()` | Reads the state from the buffer and writes the actions over it |

The buffer holds little endian 32-bit floats. Your team always attacks to the right; the away side gets the pitch turned round. The pitch is 100 by 56, with the goals at x=0 and x=100 between y=21 and y=35.

| In | Meaning |
| --- | --- |
| 0, 1 | Ticks played, ticks in the match |
| 2, 3 | Your goals, their goals |
| 4 to 7 | Ball x, y and velocity x, y |
| 8 | Who has the ball: -1 nobody, 0 to 4 yours, 5 to 9 theirs |
| 10 to 49 | Ten players, four floats each (x, y, velocity x, y): yours first with the keeper in front, then theirs |

| Out | Meaning |
| --- | --- |
| 0 to 14 | Five players, three floats each: move x, move y, buttons |

Buttons add up: 1 pass, 2 shoot, 4 tackle, 8 sprint.

A bot gets 32 MB of memory and 20 ms per tick, and has no files, no network and no clock. If it crashes or runs out of time it stops for the rest of the match and its players stand still.

[`examples/bots/chaser`](examples/bots/chaser/main.go) is a small bot in Go to start from. Build it and put it in a league with the built in CPU:

```sh
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o chaser.wasm ./examples/bots/chaser
kickoff league --save replays chaser.wasm cpu:easy cpu:normal cpu:hard
```

```
chaser 1 - 5 cpu:easy
chaser 0 - 5 cpu:normal
chaser 1 - 10 cpu:hard
cpu:easy 7 - 0 chaser
cpu:easy 0 - 1 cpu:normal
cpu:easy 0 - 3 cpu:hard
cpu:normal 4 - 0 chaser
cpu:normal 2 - 2 cpu:easy
cpu:normal 0 - 3 cpu:hard
cpu:hard 13 - 0 chaser
cpu:hard 3 - 1 cpu:easy
cpu:hard 3 - 1 cpu:normal

           team  P  W  D  L  GF  GA  Pts
  1    cpu:hard  6  6  0  0  35   3   18
  2  cpu:normal  6  3  1  2  13   8   10
  3    cpu:easy  6  2  1  3  15  10    7
  4      chaser  6  0  0  6   2  44    0
```

Every team plays every other at home and away. `--save` keeps a replay of each match, to watch with `kickoff replay replays/1-chaser-v-cpu-hard.kickoff`. The league runs on your machine; there is no hosted one.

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
| normal v easy | 618 | 187 | 195 | 1.84 - 0.90 |
| hard v easy | 788 | 151 | 61 | 2.19 - 0.48 |

A thousand three minute matches take about five seconds on a laptop (i9-12900H): one tick of the match, both teams thinking included, costs around 430 ns and allocates nothing. Drawing a 120x40 pitch takes about 0.13 ms. To measure it yourself:

```sh
go test ./internal/ai ./internal/render -run xxx -bench . -benchmem
```

## How it works

- `internal/sim` is the match: players, ball, goals and rules on a fixed 60 Hz step. It never reads the clock or the terminal and owns its random numbers, so the same seed and the same actions always give the same match. Replays, the headless mode and the tests depend on that.
- `internal/ai` plays a team. Every player has a formation spot that slides with the ball; the one nearest the ball leaves it to press or to attack. Levels differ in how often a player thinks, how well he aims and how readily he tackles.
- `internal/input` deals with the keyboard. Most terminals report a key going down but never coming up, so a press keeps you running for a moment and the key repeats that follow renew it. When the terminal supports the kitty keyboard protocol the game uses real key releases instead.
- `internal/render` turns the world into half block cells, `internal/ui` holds the screens, `internal/replay` the saved matches and `internal/narrate` the commentary.
- `internal/server` is the ssh server, built on [Wish](https://github.com/charmbracelet/wish). Each room steps its own match in a goroutine and every session draws that same match.
- `internal/bot` runs WebAssembly teams with [wazero](https://wazero.io), and `internal/league` plays them against each other.

## Notes

- Without key release events a single tap moves the player for about half a second, because the game has to wait out the keyboard's repeat delay before it can tell a tap from a hold. Diagonals are unreliable in that mode too: terminals only repeat the last key pressed. The bottom right corner of the match says `keys: release` or `keys: repeat` so you know which one you got.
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
