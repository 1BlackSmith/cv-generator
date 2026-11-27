FROM node:22-bookworm-slim AS frontend
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY index.html tsconfig.json tsconfig.app.json tsconfig.node.json vite.config.ts ./
COPY src ./src
RUN npx tsc -b && npx vite build

FROM golang:1.25-bookworm AS backend
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /folio-cv-api ./cmd/api
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /folio-cv-mcp ./cmd/mcp

FROM chromedp/headless-shell:stable@sha256:7f8ec4782f1b138c30900e65ae53795d5966fbf52168b8fc062843db3e6d5be5
WORKDIR /app
COPY --from=backend /folio-cv-api /usr/local/bin/folio-cv-api
COPY --from=backend /folio-cv-mcp /usr/local/bin/folio-cv-mcp
COPY --from=frontend /app/dist ./dist
ENV PORT=3001 \
    CHROME_PATH=/headless-shell/headless-shell \
    HOME=/tmp \
    XDG_CONFIG_HOME=/tmp/chrome \
    PDF_WORKERS=4 \
    PDF_QUEUE_SIZE=16
EXPOSE 3001
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/folio-cv-api"]
