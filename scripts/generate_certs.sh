#!/usr/bin/env sh

# Create the certs directory if it doesn't exist
mkdir -p ./certs

echo "[+] Generating Ed25519 Certificate Authority (CA)..."
openssl req -x509 -newkey ed25519 -keyout ./certs/ca-key.pem -out ./certs/ca-cert.pem -days 365 -nodes -subj "/CN=QKD-CA"

echo "[+] Creating SAN extension file for Go TLS compatibility..."
echo "subjectAltName=DNS:localhost,IP:127.0.0.1" > ./certs/san.ext

echo "[+] Generating QKD Server Certificate with SAN..."
openssl req -newkey ed25519 -keyout ./certs/server-key.pem -out ./certs/server-req.pem -nodes -subj "/CN=localhost"
openssl x509 -req -in ./certs/server-req.pem -CA ./certs/ca-cert.pem -CAkey ./certs/ca-key.pem -CAcreateserial -out ./certs/server-cert.pem -days 365 -extfile ./certs/san.ext

echo "[+] Generating Gateway (Client) Certificate..."
openssl req -newkey ed25519 -keyout ./certs/client-key.pem -out ./certs/client-req.pem -nodes -subj "/CN=Thesis-QKD-Gateway"
openssl x509 -req -in ./certs/client-req.pem -CA ./certs/ca-cert.pem -CAkey ./certs/ca-key.pem -CAcreateserial -out ./certs/client-cert.pem -days 365

echo "[+] Cleaning up temporary certificate signing requests and extensions..."
rm ./certs/san.ext
rm ./certs/server-req.pem
rm ./certs/client-req.pem

echo "[+] Certificates generated successfully in ./certs/"