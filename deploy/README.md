# Hosting the site

The site runs in a Docker container, behind a
[Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/):
a second container, `cloudflared`, connects out to Cloudflare, which
forwards visitors to the site through that connection. So no ports are
opened on the server or the router, the server's address isn't public, and
Cloudflare provides HTTPS, which browsers need for gamepads.

The site's container has no access to the internet, or to the server's
files, runs as a user that isn't root, and can't write anywhere. The relay
limits how many netplay games can run at once, and how many connections
each visitor can have open.

## Setting it up

1. In the Cloudflare dashboard, with a domain on Cloudflare, go to Zero
   Trust, then Networks, then Tunnels, and create a tunnel, choosing
   Docker. Copy the token from the command it shows (the long string after
   `--token`).
2. Give the tunnel a public hostname, like `play.example.com`, with the
   service `http://web:8080`.
3. On the server, in a copy of this repository, put the token in
   `deploy/.env`, which git ignores:

       TUNNEL_TOKEN=eyJ...

4. Build and start it:

       cd deploy
       docker compose up -d --build

   The first build takes a while, as it builds Rust's wasm-bindgen.

Then open the hostname. To update it, pull the repository, and run the same
`docker compose up -d --build`.

## Trying it without the tunnel

    docker build -t super-relax-turbo .
    docker run --rm -p 127.0.0.1:8080:8080 super-relax-turbo

and open http://127.0.0.1:8080.
