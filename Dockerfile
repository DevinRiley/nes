# Builds the site, and a small image that serves it, with the netplay relay:
#
#	docker build -t super-relax-turbo .
#	docker run -p 8080:8080 super-relax-turbo
#
# deploy/ runs it on a server, behind a Cloudflare Tunnel.

# Building needs Go, Rust, with wasm-bindgen, and Node, as cmd/webserver does
FROM rust:1-bookworm AS build
COPY --from=golang:1.26-bookworm /usr/local/go /usr/local/go
COPY --from=node:22-bookworm-slim /usr/local/bin/node /usr/local/bin/node
COPY --from=node:22-bookworm-slim /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm
ENV PATH=/usr/local/go/bin:$PATH
RUN rustup target add wasm32-unknown-unknown
# the same version as the snes-web crate's wasm-bindgen, in snes/Cargo.lock
RUN cargo install wasm-bindgen-cli --version 0.2.130 --locked

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go run ./cmd/webserver -out /site
RUN CGO_ENABLED=0 go build -trimpath -ldflags=-s -o /webserver ./cmd/webserver

# Serving needs only the server and the site, run as a user that isn't root
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /site /site
COPY --from=build /webserver /webserver
EXPOSE 8080
ENTRYPOINT ["/webserver", "-site", "/site", "-addr", ":8080"]
CMD ["-max-rooms", "100", "-max-per-client", "6"]
