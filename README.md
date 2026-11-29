# Go HTTP Load Balancer

This project implements a simple HTTP load balancer in Go, which distributes incoming requests to multiple backend servers. The load balancer monitors the health of backend servers and routes requests to healthy servers using a round-robin algorithm.

## Project Structure

The project consists of the following components:

- **Load Balancer**: The main component that handles incoming requests and forwards them to backend servers.
- **Backend Servers**: Two backend servers, each running in a separate folder, which respond to requests and provide basic health check endpoints.

### Folder Structure

    ├── loadbalancer/
    │ ├── golb.go # Load balancer implementation
    ├── backend/
    │ ├── backend.go # Backend server 1 implementation
    ├── backend2/
    │ ├── backend.go # Backend server 2 implementation
    └── README.md # This file


## Getting Started

### Prerequisites

- [Go](https://golang.org/doc/install) 1.18 or later
- Basic knowledge of Go programming

### Running the demo

From the repository root, run each command in a separate terminal.

```bash
go run ./backend
```

```bash
go run ./backend2
```

```bash
go run ./loadbalancer
```

Send requests with `curl http://localhost/` to see the responding backend.

## Features

- **Round-Robin Load Balancing**: Distributes incoming requests evenly across backend servers.
- **Health Check Monitoring**: Continuously monitors the health of backend servers and avoids routing requests to unhealthy servers.
- **Dynamic Server Recovery**: Automatically redirects traffic to a server when it becomes healthy again after a failure.

## Troubleshooting

- **Connection Refused**: Ensure that both backend servers are running before starting the load balancer.
- **502 Bad Gateway**: Forwarding to the selected backend failed. **503 Service Unavailable**: All backends are marked unhealthy. Check the backend processes and their `/hc` endpoints.

## Contributing

Contributions are welcome! Please open an issue or submit a pull request with any improvements or bug fixes.

## License

This project is licensed under the MIT License.
