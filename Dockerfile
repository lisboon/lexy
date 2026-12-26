FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
ARG SERVICE
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /service "./cmd/${SERVICE:?}"

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /service /service
EXPOSE 8080 9090
ENTRYPOINT ["/service"]
