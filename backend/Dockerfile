FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY core/ core/
COPY bot/ bot/
RUN CGO_ENABLED=0 go build -trimpath -o /out/core ./core/cmd/core \
 && CGO_ENABLED=0 go build -trimpath -o /out/bot ./bot/cmd/bot

FROM alpine:3.23 AS runtime
RUN apk add --no-cache ca-certificates && adduser -D -H app
USER app

FROM runtime AS core
COPY --from=build /out/core /usr/local/bin/core
ENTRYPOINT ["core"]

FROM runtime AS bot
COPY --from=build /out/bot /usr/local/bin/bot
ENTRYPOINT ["bot"]
