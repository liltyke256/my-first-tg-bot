FROM golang:1.21-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN go build -o /bot .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates && mkdir -p /data
COPY --from=build /bot /usr/local/bin/bot
ENV PORT=8080 DATA_DIR=/data MAX_TG_FILE_MB=20
EXPOSE 8080
CMD ["bot"]
