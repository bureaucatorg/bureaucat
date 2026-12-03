# Build context is the repo root (shared by docker-compose and goreleaser).
# The build stage runs natively; its output is static files, so multi-arch needs no QEMU.
FROM --platform=$BUILDPLATFORM oven/bun:1.4.4-slim AS build
WORKDIR /app
COPY landing/package.json landing/bun.lock ./
RUN bun install --frozen-lockfile
COPY landing/index.html landing/vite.config.ts landing/tsconfig.json ./
COPY landing/scripts ./scripts
COPY landing/src ./src
COPY landing/public ./public
RUN bun run build

FROM nginxinc/nginx-unprivileged:1.29-alpine
ENV APP_URL=""
ENV CF_ANALYTICS_TOKEN=""
COPY landing/nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY landing/nginx/security-headers.conf /etc/nginx/snippets/security-headers.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 8080
