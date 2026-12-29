FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /semaflag ./cmd/semaflag

# Holds only the program and trusted certificates: no shell and no root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /semaflag /semaflag
ENTRYPOINT ["/semaflag"]
CMD ["serve"]
