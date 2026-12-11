FROM golang:1.25

WORKDIR /frontend

COPY . /frontend

EXPOSE 8080

ENTRYPOINT [ "go", "run", "frontend/server.go"]
