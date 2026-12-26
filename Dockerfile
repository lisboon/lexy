FROM arigaio/atlas:1.4.8-community AS migrations
COPY internal/inventory/postgres/migrations /inventory
COPY internal/matchmaking/postgres/migrations /matchmaking
USER 65532

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
ARG SERVICE TARGETOS TARGETARCH
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /service "./cmd/${SERVICE:?}"

FROM gcr.io/distroless/static-debian13:nonroot AS service
COPY --from=build /service /service
EXPOSE 8080 9090
ENTRYPOINT ["/service"]
