# Base images are pinned to a major version (Node LTS, Go minor, Alpine release)
# so rebuilds pick up patch and security updates automatically, while major
# upgrades stay a deliberate change. The Go builder and the runtime image must
# use the same Alpine release, so the binary is linked against the same libvips
# it runs with.

# The frontend stage only produces static files, so it runs on the build
# machine's own platform and its base image never ships in the final image.
FROM --platform=$BUILDPLATFORM node:26-trixie-slim AS frontend

ARG KOITO_VERSION
ENV VITE_KOITO_VERSION=$KOITO_VERSION
ENV BUILD_TARGET=docker

WORKDIR /client
RUN npm install -g corepack
RUN corepack enable && corepack prepare yarn@4 --activate
COPY ./client .
RUN yarn install

RUN yarn run build

RUN find ./build/client -type f \( -name "*.js" -o -name "*.css" -o -name "*.html" -o -name "*.svg" \) -exec gzip -k -9 {} \;

FROM golang:1.27-alpine3.24 AS backend

ARG KOITO_VERSION
ENV CGO_ENABLED=1
ENV GOOS=linux

WORKDIR /app

RUN apk add --no-cache build-base pkgconf vips-dev

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -ldflags "-X main.Version=$KOITO_VERSION" -o app ./cmd/api


FROM alpine:3.24 AS final

WORKDIR /app

# vips-heif: decode AVIF/HEIC artwork (JPEG, PNG and WebP are built into vips).
# ca-certificates: HTTPS calls to MusicBrainz, image sources and relays.
# Timezone data is embedded in the binary (time/tzdata), so tzdata isn't needed.
RUN apk upgrade --no-cache && \
	apk add --no-cache vips vips-heif ca-certificates

COPY --from=backend /app/app ./app
COPY --from=frontend /client/build ./client/build
COPY ./client/public ./client/public
COPY ./assets ./assets
COPY ./db ./db

EXPOSE 4110

ENTRYPOINT ["./app"]
