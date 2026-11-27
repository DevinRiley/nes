The emulators' web pages: one to choose a console, and one for each console,
which share everything but their emulators:

- `home/` is the page to choose a console, with a 3D controller for each,
  from `models/` (see its credits). The logo's intro is in `intro.css`.
- `shell/` is the page: choosing a game, the picture, sound, controls, saves,
  and netplay. It only knows a console through `shell/emulator.ts`.
- `netplay/` runs two player games over the network with rollback, through
  the relay server in `../netplay/relay`, or directly between browsers,
  peer to peer, with WebRTC, when they can (`netplay/direct.ts`). It's a
  port of the Go `netplay` package, which the NES's native player uses, and
  they can play each other.
- `nes/` and `snes/` describe each console, and wrap its emulator:
  `../cmd/web`, in Go, and `../snes/web`, in Rust.

`go run ./cmd/webserver`, in the repository's root, builds and serves it all.

    npm ci
    npm run check   # type check, after building the SNES once
    npm test
