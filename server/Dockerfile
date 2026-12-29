# syntax=docker/dockerfile:1
# Official current patch builder tag verified before this release.
FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
ARG GIT_SHA=dev
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-$(go env GOARCH)} go build -trimpath -ldflags="-s -w -X main.buildRevision=${GIT_SHA}" -o /out/server ./
RUN mkdir -p /out/data /out/cache && chmod 700 /out/data /out/cache

# Minimal audio-only decoder: no file/network protocols or external libraries.
FROM debian:bookworm-slim AS spoken-decoder
RUN apt-get update && apt-get install -y --no-install-recommends build-essential pkg-config xz-utils ca-certificates && rm -rf /var/lib/apt/lists/*
ADD --checksum=sha256:1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433 https://ffmpeg.org/releases/ffmpeg-9.1.tar.xz /src/ffmpeg.tar.xz
WORKDIR /src
RUN tar -xf ffmpeg.tar.xz && cd ffmpeg-9.1 && \
    ./configure --prefix=/out --disable-everything --disable-autodetect --disable-network \
      --disable-doc --disable-debug --disable-x86asm --enable-small --enable-ffmpeg --disable-ffprobe \
      --disable-avdevice --disable-swscale --enable-protocol=pipe,fd --enable-demuxer=matroska,mov \
      --enable-decoder=aac,opus,vorbis --enable-parser=aac,opus,vorbis \
      --enable-muxer=pcm_s16le --enable-encoder=pcm_s16le --enable-filter=aresample,aformat,anull && \
    make -j2 && make install && \
    mkdir -p /out/licenses && cp COPYING.LGPLv2.1 LICENSE.md /out/licenses/

FROM gcr.io/distroless/base-debian12:nonroot
COPY --from=spoken-decoder /out/bin/ffmpeg /app/spoken-ffmpeg
COPY --from=spoken-decoder /out/licenses/ /app/licenses/ffmpeg/
ENV COACH_TRANSCRIPTION_DECODER=/app/spoken-ffmpeg
WORKDIR /app
COPY --from=build /out/server /app/server
COPY web/translator-selection.mjs web/translator-followup.mjs web/translator-followup.css web/bootstrap.js web/index.html web/app.mjs web/core.mjs web/i18n.mjs web/episode.mjs web/episode-view.mjs web/episode-i18n.mjs web/episode.css web/styles.css web/favicon.svg web/apple-touch-icon.png web/apple-sign-in-de.png web/apple-sign-in-en.png web/apple-sign-in-ru.png web/apple-sign-in-es.png web/apple-sign-in-fr.png /app/web/
COPY web/coach-camera.mjs web/coach-spoken.mjs web/coach-spoken-view.mjs web/coach.mjs web/coach-state.mjs web/coach-chat.mjs web/coach-presentation.mjs web/coach-activity.mjs web/coach.css /app/web/
COPY web/dictation-assessment.mjs web/dictation.mjs web/dictation-playback.mjs web/dictation-state.mjs web/dictation-journal.mjs web/dictation-cache.mjs web/dictation-i18n.mjs web/dictation.css /app/web/
ENV WEB_ASSET_DIR=/app/web
COPY web/profile-sync.mjs /app/web/
COPY --from=build --chown=65532:65532 /out/data /app/data
COPY --from=build --chown=65532:65532 /out/cache /app/cache
ENV HOST=0.0.0.0 PORT=8787 HISTORY_PATH=/app/data/history.json TTS_CACHE_DIR=/app/cache
EXPOSE 8787
USER nonroot:nonroot
ENTRYPOINT ["/app/server"]
