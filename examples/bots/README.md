# Writing a bot

A bot is a WebAssembly module that plays a whole team. Sixty times a second it is handed the state of the match and answers with what its five players do. Any language that compiles to WebAssembly works; [`chaser`](chaser/main.go) is one in Go.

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
