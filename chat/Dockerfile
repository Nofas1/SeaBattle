FROM golang:1.25 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download github.com/gorilla/websocket
COPY chat ./chat
RUN go build -o /chat-server ./chat

FROM golang:1.25

COPY --from=build /chat-server /chat-server
EXPOSE 28080

ENTRYPOINT ["/chat-server"]
