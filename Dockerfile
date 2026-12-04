FROM node:22-alpine AS dashboard
WORKDIR /src/apps/dashboard
COPY apps/dashboard/package*.json ./
RUN npm ci
COPY apps/dashboard/ ./
# Vite writes to ../server/internal/web/dist
RUN npm run build

FROM golang:1.24-alpine AS server
WORKDIR /src/apps/server
COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download
COPY apps/server/ ./
COPY --from=dashboard /src/apps/server/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20
RUN adduser -D -u 10001 proteus && mkdir /data && chown proteus /data
USER proteus
ENV DB_PATH=/data/proteus.db PORT=8080
VOLUME /data
EXPOSE 8080
COPY --from=server /out/server /usr/local/bin/server
ENTRYPOINT ["server"]
