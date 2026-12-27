# Changes

## 0.6.6

- Fixed: signs stayed blank on a real Xbox. Coloured beds and potted plants are done the same way, so they were probably affected too. Brickie taps those blocks the way a player does, and the console ignores a tap that names the block by the wrong number. MapDrop worked the numbers out from a list that had fallen behind the game. It now reads them from the console.
- If signs, beds or plants still can't be done, MapDrop says what went wrong and offers a report to copy.
- To fix a map that's already built, join its world and press **Try those details again**. There's no need to rebuild.
- Checked on a simulated console that ignores wrong numbers. Not yet confirmed on a real Xbox.

## 0.6.5

- Updated a networking library with a known fault ([GO-2026-5942](https://pkg.go.dev/vuln/GO-2026-5942)) that could have crashed the app. Nothing else has changed.
- Checked on a simulated console. Not yet run on a real Xbox.

## 0.6.4

The first public version.

- Building is tested on a real Xbox. PS5 and Switch should work the same way, but nobody has tried them on a real console yet.
- Signs, bed colours and potted plants have only been checked on test servers so far.
