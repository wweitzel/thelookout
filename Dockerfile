# syntax=docker/dockerfile:1

FROM golang:1.26-alpine

WORKDIR /app

COPY go.mod .
COPY cmd cmd

RUN go build -o bin/api ./cmd/api

CMD [ "./bin/api" ]
