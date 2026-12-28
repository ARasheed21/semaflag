FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /hosting .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /hosting /hosting
ENTRYPOINT ["/hosting"]
