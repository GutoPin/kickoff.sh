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

`kickoff` is an arcade football game that runs in a terminal: five against five with keepers, a walled pitch so the ball never goes out, a three minute match and a slow motion replay of every goal. You play one team, the CPU plays the other and your team mates.

The pitch is drawn with half blocks (`▀`), two pixels per character cell, and scales to the size of the window.

## Install

```sh
go install github.com/GutoPin/kickoff.sh/cmd/kickoff@latest
```

Requires Go 1.26 or newer and a terminal with 24-bit colour. So far it has only been run on Linux, under WSL.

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
| `esc` | Back to the menu |

You always control the player with the ball, or the one nearest to it when the other team has it. Your keeper looks after himself until he is holding the ball.

The menu sets the level (easy, normal, hard), both shirts, the pitch, the length of the match and the language of the commentary: English, Spanish or Portuguese.

```sh
kickoff --level hard --lang es   # start the menu with these picked
kickoff --demo                   # cpu against cpu, until you leave
kickoff --seed 3                 # the same kickoff and the same cpu mistakes every time
```

## Replays

A match is its seed plus what every player did on every tick, so a whole match saves to a small file and plays back exactly.

```sh
kickoff --record derby.kickoff   # written when the match reaches full time
kickoff replay derby.kickoff
```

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

## Notes

- Without key release events a single tap moves the player for about half a second, because the game has to wait out the keyboard's repeat delay before it can tell a tap from a hold. Diagonals are unreliable in that mode too: terminals only repeat the last key pressed. The bottom right corner of the match says `keys: release` or `keys: repeat` so you know which one you got.
- It is arcade football. There are no fouls, offsides, throw-ins or corners; the ball bounces off the walls.
- A shot heading roughly for the goal is pulled inside the posts, since eight directions are not enough to aim with. The keeper still saves most of them.
- Sprint is a one second burst with a three second rest, not a held key, for the same keyboard reason.
- Replay files are tied to the version that wrote them. They should play the same on another machine, since the sim avoids fused multiply-add, but that has only been checked on amd64.
- A recording is only written at full time. Leaving early saves nothing.
- The menu is in English only; the language setting changes the commentary.
- In the stats, a shot is a hard kick aimed at the other goal and a save is a shot the keeper caught or pushed away. Clearances count as neither.

## Development

```sh
go test ./...
go run ./cmd/kickoff
```

## License

MIT
