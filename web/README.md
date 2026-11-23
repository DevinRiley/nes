Code the emulators' web pages share. `netplay/` runs two player games over
the network with rollback, through the relay server in `netplay/relay`, for
any console: it's a port of the Go `netplay` package, which the NES's Go
player uses, for players that run in the browser, like the SNES's.

    npm ci
    npm run check   # type check
    npm test
