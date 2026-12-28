# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src
RUN npm install -g pnpm@10.28.0
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY sdk/typescript/package.json sdk/typescript/
COPY web/package.json web/
RUN pnpm install --frozen-lockfile --filter @mofubot/web
COPY logo logo
# 独立前端用的 mofubot/app.js 由这里的源码打包
COPY sdk/typescript/src sdk/typescript/src
COPY web web
RUN pnpm --filter @mofubot/web build

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
ARG GOPROXY=https://goproxy.cn,direct
ARG BUILD=
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV GOPROXY=$GOPROXY CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist web/dist
RUN go build -trimpath -ldflags "-s -w -X main.build=${BUILD}" -o /out/mofubot ./cmd/mofubot && mkdir -p /out/data
RUN for dir in examples/plugin-toolbox plugins/*; do [ -d "$dir" ] || continue; id=$(basename "$dir" | sed s/^plugin-//) && mkdir -p "/out/plugins/$id" && go build -trimpath -ldflags "-s -w" -o "/out/plugins/$id/plugin" "./$dir" && cp "$dir/plugin.json" "$dir/capabilities.json" "/out/plugins/$id/" || exit 1; done

FROM gcr.io/distroless/static-debian12:nonroot
LABEL io.containers.autoupdate="registry"
COPY --from=build /out/mofubot /usr/local/bin/mofubot
COPY --from=build /out/plugins /usr/local/share/mofubot/plugins
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV MOFUBOT_DATA_DIR=/data MOFUBOT_PLUGIN_BUNDLE=/usr/local/share/mofubot/plugins
VOLUME /data
EXPOSE 8787
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s CMD ["/usr/local/bin/mofubot", "health"]
ENTRYPOINT ["/usr/local/bin/mofubot"]
CMD ["serve"]
