# syntax=docker/dockerfile:1

FROM golang:1.26-alpine

WORKDIR /app

COPY go.mod go.sum ./
COPY cmd cmd

RUN go build -o bin/api ./cmd/api
RUN go build -o bin/chat ./cmd/chat
RUN go build -o bin/lookout ./cmd/lookout

CMD [ "./bin/api" ]
