FROM golang:1.18.3 as build

COPY bot/ /usr/src/
WORKDIR /usr/src/
RUN go build -o bot .

FROM debian:11-slim

ARG BUILD
ENV BUILD=${BUILD:-latest}
ENV LOGLEVEL=INFO
ENV HEARTBEAT=true

COPY --from=build /usr/src/bot /app/bot
ENTRYPOINT /app/bot
