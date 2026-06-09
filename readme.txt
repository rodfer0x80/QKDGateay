# Master's Thesis: Quantum-Safe Cryptographic Gateway

This project is a prototype of a **Quantum Key Distribution (QKD) Gateway** featuring a highly available **Hybrid Post-Quantum Cryptography (PQC) fallback** mechanism. 

Designed to simulate a real-world enterprise deployment, the architecture strictly separates the quantum hardware layer from the routing gateway layer. The two components communicate using the industry-standard **ETSI GS QKD 014** REST API over mutually authenticated TLS (mTLS).

## Architecture & Code Explanation

The project is divided into two distinct microservices to model how real hardware is deployed in a datacenter:

### 1. kms-server (Component 1 - The Mock QKD Appliance)
This service acts as the "black box" QKD hardware provided by vendors like Toshiba or ID Quantique.
* The Physics Simulator: Instead of purely randomizing data, the server uses a mathematical model to simulate a physical point-to-point fiber optic link. It calculates the channel transmittance using T = 10^(-alpha * L / 10) (where alpha is fiber attenuation and L is distance). It models photon detection based on Quantum Efficiency (eta) and introduces noise via Dark Count Rates (p_dark). 
* Key Generation: It uses a simulated BB84 protocol over this physical model to sift bits and establish a raw key.
* Telemetry & API: It calculates the real-time Quantum Bit Error Rate (QBER). If the QBER is within safe limits (<11%), it serves the symmetric key via an ETSI GS QKD 014 compliant JSON response.
* Security: It binds to port 8443 and strictly requires an Ed25519 client certificate to prevent unauthorized key harvesting.

### 2. gateway-client (Component 2 - The Cryptographic Router)
This is the core focus of the thesis—the gateway that consumes the quantum keys and protects the network.
* mTLS Authentication: The client loads its own Ed25519 certificate to prove its identity to the KMS server.
* Cryptographic Agility: The gateway polls the KMS for key material. If the physical quantum link degrades (e.g., QBER > 11% triggering a 503 error) or the appliance completely disconnects, the gateway instantly executes a mathematical fallback.
* Hybrid PQC: The fallback utilizes Cloudflare's CIRCL library to establish a secure key using Kyber768-X25519 (combining classical elliptic curves with NIST-standardized lattice-based math).

---

## Project Structure

QKDGateway/
├── certs/                      # Generated mTLS certificates (Ed25519 + SANs)
├── gateway-client/
│   ├── main.go                 # Gateway polling, mTLS logic, and PQC fallback
│   ├── go.mod
│   └── go.sum
├── kms-server/
│   ├── main.go                 # Physics simulator, BB84, and ETSI REST API
│   ├── go.mod
│   └── go.sum
└── scripts/
    └── generate_certs.sh       # Bash script to generate strict Go-compliant certs

---

## Quick Start Guide

### Prerequisites
* Go 1.26+ installed.
* OpenSSL installed (for certificate generation).

### 1. Generate Cryptographic Identities
Before running the services, generate the local Certificate Authority (CA) and the mTLS certificates required by the Go 1.26+ strict SAN enforcements.

chmod +x scripts/generate_certs.sh
./scripts/generate_certs.sh
*(Verify that the certs/ directory is populated with the .pem files.)*

### 2. Start the Mock QKD Server
Open a terminal and start the Key Management System (KMS):

cd kms-server
go mod tidy
go build -o ../kms-server.elf main.go
cd ..
./kms-server.elf
*(The server will bind to localhost:8443 and wait for authenticated ETSI requests.)*

### 3. Run the Gateway Client
Open a second terminal and trigger the gateway key negotiation:

cd gateway-client
go mod tidy
go build -o ../gateway-client.elf main.go
cd ..
./gateway-client.elf

---

## Demonstrating the QBER Failover (Thesis Demo)

To prove the robustness of the gateway for a thesis defense, you can simulate environmental degradation or a severed fiber link:

1. Open kms-server/main.go.
2. Locate the QuantumHardware struct initialization inside the handleEncapsulate function.
3. Change FiberLengthKM: 50.0 to FiberLengthKM: 150.0 (Simulating a drastic increase in fiber distance or a physical tap/bend in the line).
4. Recompile and restart the kms-server.elf.
5. Run the gateway-client.elf again.

Expected Result: The physics simulator will calculate a massive drop in photon transmittance. Dark counts will dominate the signal, causing the QBER to spike past the 11% safety threshold. The server will safely refuse to serve the key, returning a 503 Service Unavailable. The Gateway will catch this error, print a warning, and instantly secure the link using the Kyber768-X25519 PQC fallback.

---

## Migration Guide: Moving to Real QKD Hardware

This architecture was specifically designed to make the transition to physical QKD appliances (e.g., Toshiba, IDQ) completely seamless. When real hardware is acquired:

1. Discard Component 1: The entire kms-server directory can be archived. The physical 2U rack server provided by the vendor will replace it, handling all quantum physics and BB84 sifting internally in hardware.
2. Update the Gateway URL: In gateway-client/main.go, change the target URL from the local mock server to the management IP address of the physical QKD appliance:
   
   // From:
   client.Post("https://localhost:8443/api/v1/keys/encapsulate", ...)
   
   // To:
   client.Post("https://<APPLIANCE_IP>:<PORT>/api/v1/keys/encapsulate", ...)
   
3. Swap the Certificates: Replace the locally generated client-cert.pem and ca-cert.pem in the certs/ directory with the real client certificates provisioned by the QKD vendor's internal PKI.

The underlying gateway logic, the ETSI JSON parsing, and the Hybrid PQC fallback mechanism require zero architectural changes.
