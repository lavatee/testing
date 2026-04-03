FROM golang:1.25.3-alpine
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o main ./main.go
CMD [ "./main" ]
EXPOSE 8080:8080